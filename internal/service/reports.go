package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"task134-irrigate/internal/canalnet"
	"task134-irrigate/internal/clock"
	"task134-irrigate/internal/gate"
	"task134-irrigate/internal/hydraulics"
	"task134-irrigate/internal/model"
	"task134-irrigate/internal/recovery"
	"task134-irrigate/internal/store"
)

// ReconcileAll rebuilds the derived scheduling state from authoritative
// tables and verifies the reservoir storage snapshot.
func (s *Service) ReconcileAll(ctx context.Context) (*recovery.Report, error) {
	rep, err := recovery.New(s.store).ReconcileAll(ctx)
	if err != nil {
		return nil, err
	}
	return rep, nil
}

// ReachFlowReport is the current flow in a reach and its loss.
type ReachFlowReport struct {
	ReachID string `json:"reach_id"`
	Flow    int64  `json:"flow"`    // L/s upstream inflow
	Loss    int64  `json:"loss"`    // L/s conveyance loss
	Outflow int64  `json:"outflow"` // L/s downstream outflow
}

// ReachFlows reports the active flow in every reach at the current clock.
func (s *Service) ReachFlows(ctx context.Context) ([]ReachFlowReport, error) {
	now := s.clock.Now()
	flows, err := s.activeReachFlows(ctx, now)
	if err != nil {
		return nil, err
	}
	reaches, err := s.store.ListReaches(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(reaches, func(i, j int) bool { return reaches[i].ID < reaches[j].ID })
	out := make([]ReachFlowReport, 0, len(reaches))
	for _, r := range reaches {
		f := flows[r.ID]
		loss := hydraulics.LossPerSecond(f, r)
		out = append(out, ReachFlowReport{ReachID: r.ID, Flow: f, Loss: loss, Outflow: f - loss})
	}
	return out, nil
}

// MassBalance reports per-reach and reservoir mass balance at the current clock.
func (s *Service) MassBalance(ctx context.Context) ([]model.QualityResult, error) {
	now := s.clock.Now()
	active, err := s.store.ListActiveRequests(ctx)
	if err != nil {
		return nil, err
	}
	reaches, err := s.store.ListReaches(ctx)
	if err != nil {
		return nil, err
	}
	reachByID := map[string]model.Reach{}
	for _, r := range reaches {
		reachByID[r.ID] = r
	}
	return s.massBalanceAt(ctx, active, reachByID, now), nil
}

// Deliveries lists all delivery records.
func (s *Service) Deliveries(ctx context.Context) ([]model.DeliveryRecord, error) {
	return s.store.ListDeliveryRecords(ctx)
}

// GetDeliveryRecord returns the delivery record for a request.
func (s *Service) GetDeliveryRecord(ctx context.Context, requestID string) (model.DeliveryRecord, error) {
	return s.store.GetDeliveryRecord(ctx, requestID)
}

// GateScheduleReport is a gate's schedule and derived opening/state at now.
type GateScheduleReport struct {
	model.GateSchedule
	Opening int64  `json:"opening"` // 0-100, derived at now
	State   string `json:"state"`   // derived GateState
}

// GateSchedules lists schedules, optionally filtered by gate or request.
func (s *Service) GateSchedules(ctx context.Context, gateID, requestID string) ([]GateScheduleReport, error) {
	scheds, err := s.store.ListGateSchedules(ctx, gateID, requestID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	gateCache := map[string]model.Gate{}
	out := make([]GateScheduleReport, 0, len(scheds))
	for _, gs := range scheds {
		g, ok := gateCache[gs.GateID]
		if !ok {
			g, err = s.store.GetGate(ctx, gs.GateID)
			if err != nil {
				return nil, err
			}
			gateCache[gs.GateID] = g
		}
		// ramp_start is open_at - lead(open_at target); approximate with the
		// stored target to derive state.
		rampStart := gs.OpenAt - gate.LeadTime(g, gs.TargetOpening)
		st := gate.StateAt(g, rampStart, gs.OpenAt, gs.CloseAt, now)
		// Derive the actual opening throughout both ramp windows instead of
		// jumping from zero to the target at open_at.
		opening := int64(0)
		switch {
		case now >= rampStart && now < gs.OpenAt:
			opening = (now - rampStart) * g.RampRate
			if opening > gs.TargetOpening {
				opening = gs.TargetOpening
			}
		case now >= gs.OpenAt && now < gs.CloseAt:
			opening = gs.TargetOpening
		case now >= gs.CloseAt:
			opening = gs.TargetOpening - (now-gs.CloseAt)*g.RampRate
			if opening < 0 {
				opening = 0
			}
		}
		out = append(out, GateScheduleReport{GateSchedule: gs, Opening: opening, State: string(st)})
	}
	return out, nil
}

// Events lists authoritative writes.
func (s *Service) Events(ctx context.Context) ([]model.Event, error) {
	return s.store.ListEvents(ctx)
}

// Clock returns the simulation clock.
func (s *Service) Clock(ctx context.Context) (int64, error) {
	return s.store.GetClock(ctx)
}

// SetClock sets the simulation clock (test/admin hook).
func (s *Service) SetClock(ctx context.Context, t int64) error {
	if err := s.store.SetClock(ctx, t); err != nil {
		return err
	}
	if fc, ok := s.clock.(*clock.FakeClock); ok {
		fc.Set(t)
	}
	s.appendEvent(ctx, "clock.set", fmt.Sprintf("%d", t))
	return nil
}

// pathSummary is a debug helper joining reach ids.
func pathSummary(ids []string) string { return strings.Join(ids, " -> ") }

// ensure unused imports stay referenced.
var (
	_ = canalnet.ReservoirOutletNode
	_ = store.PathReachIDs
)
