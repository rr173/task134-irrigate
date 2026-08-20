package service

import (
	"context"
	"fmt"
	"sort"

	"task134-irrigate/internal/clock"
	"task134-irrigate/internal/delivery"
	"task134-irrigate/internal/hydraulics"
	"task134-irrigate/internal/model"
	"task134-irrigate/internal/reservoir"
	"task134-irrigate/internal/store"
)

// AdvanceResult summarises one clock advance.
type AdvanceResult struct {
	From        int64                 `json:"from"`
	To          int64                 `json:"to"`
	Transitions []TransitionLine      `json:"transitions"`
	Storage     int64                 `json:"storage"`
	Release     int64                 `json:"release"`
	StorageOK   bool                  `json:"storage_ok"`
	Quality     []model.QualityResult `json:"quality"`
}

// TransitionLine reports a request state change caused by advancing the clock.
type TransitionLine struct {
	RequestID string `json:"request_id"`
	From      string `json:"from"`
	To        string `json:"to"`
}

// AdvanceClock moves the simulation clock forward by dt seconds and processes
// every active request's lifecycle transitions, reservoir storage update and
// mass-balance check. Storage is recomputed from the initial baseline by
// piecewise integration so it matches ReconcileAll exactly.
func (s *Service) AdvanceClock(ctx context.Context, dt int64) (AdvanceResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if dt <= 0 {
		return AdvanceResult{}, model.ErrBadValue
	}
	now := s.clock.Now()
	target := now + dt

	resList, err := s.store.ListReservoirs(ctx)
	if err != nil {
		return AdvanceResult{}, err
	}
	if len(resList) == 0 {
		return AdvanceResult{}, fmt.Errorf("%w: no reservoir", model.ErrNotFound)
	}
	res := resList[0]

	active, err := s.store.ListActiveRequests(ctx)
	if err != nil {
		return AdvanceResult{}, err
	}
	// All non-terminal-cancelled requests (including already-completed ones)
	// contribute their release windows to the storage integration; a completed
	// request's window lies in the past and must still be deducted.
	all, err := s.store.ListDeliveryRequests(ctx)
	if err != nil {
		return AdvanceResult{}, err
	}
	reaches, err := s.store.ListReaches(ctx)
	if err != nil {
		return AdvanceResult{}, err
	}
	reachByID := map[string]model.Reach{}
	for _, r := range reaches {
		reachByID[r.ID] = r
	}

	var transitions []TransitionLine
	type settled struct {
		req model.DeliveryRequest
		rec model.DeliveryRecord
	}
	var completed []settled

	err = s.store.WithTx(ctx, func(st *store.Store) error {
		for _, req := range active {
			newState := delivery.StateAt(req, target)
			if newState == req.State {
				continue
			}
			if !delivery.CanTransition(req.State, newState) &&
				!(req.State == model.StateScheduled &&
					(newState == model.StateDelivering || newState == model.StateCompleted)) {
				continue
			}
			transitions = append(transitions, TransitionLine{RequestID: req.ID, From: string(req.State), To: string(newState)})
			req.State = newState
			if newState == model.StateCompleted {
				rec := settle(req)
				completed = append(completed, settled{req, rec})
			}
			if err := st.UpdateDeliveryRequest(ctx, req); err != nil {
				return err
			}
		}
		// Settle completed requests.
		for _, c := range completed {
			if err := st.UpsertDeliveryRecord(ctx, c.rec); err != nil {
				return err
			}
			if err := st.AddUsed(ctx, c.req.WaterRightID, c.rec.Delivered); err != nil {
				return err
			}
		}
		// Recompute storage from the baseline over [0, target].
		windows := releaseWindows(all)
		storage := res.InitialStorage + reservoir.IntegrateStorage(res, windows, 0, target)
		if !reservoir.WithinBounds(res, storage) {
			return fmt.Errorf("%w: storage %d out of bounds [min %d, cap %d]", model.ErrInvariant, storage, res.MinPool, res.Capacity)
		}
		releaseAtTarget := activeReleaseAt(all, target)
		if err := st.SetReservoirStorage(ctx, res.ID, storage, releaseAtTarget); err != nil {
			return err
		}
		if err := st.SetClock(ctx, target); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return AdvanceResult{}, err
	}

	// Advance the injected clock so subsequent calls see the new time.
	if fc, ok := s.clock.(*clock.FakeClock); ok {
		fc.Set(target)
	}

	s.appendEvent(ctx, "clock.advance", fmt.Sprintf("%d", dt))

	// Quality: recompute reach flows at target and check mass balance.
	res2, _ := s.store.GetReservoir(ctx, res.ID)
	quality := s.massBalanceAt(ctx, active, reachByID, target)
	releaseAtTarget := activeReleaseAt(all, target)
	return AdvanceResult{
		From:        now,
		To:          target,
		Transitions: transitions,
		Storage:     res2.Storage,
		Release:     releaseAtTarget,
		StorageOK:   true,
		Quality:     quality,
	}, nil
}

// releaseWindows extracts the [scheduled_at, close_at] release windows of
// every request that ever released water (cancelled and zero-flow curtailed
// requests excluded). Completed requests are included so their past release
// remains deducted from the storage integral.
func releaseWindows(requests []model.DeliveryRequest) []reservoir.ReleaseWindow {
	var out []reservoir.ReleaseWindow
	for _, req := range requests {
		if req.State == model.StateCancelled {
			continue
		}
		if req.State == model.StateCurtailed && req.ActualFlow <= 0 {
			continue
		}
		if req.ActualFlow <= 0 {
			continue
		}
		closeAt := req.ScheduledAt + req.Duration
		if closeAt <= req.ScheduledAt {
			continue
		}
		out = append(out, reservoir.ReleaseWindow{
			Start: req.ScheduledAt, End: closeAt, Release: req.ReleaseFlow,
		})
	}
	return out
}

// activeReleaseAt sums the release_flow of requests whose release window covers t.
func activeReleaseAt(requests []model.DeliveryRequest, t int64) int64 {
	var sum int64
	for _, req := range requests {
		if req.State == model.StateCancelled {
			continue
		}
		if req.State == model.StateCurtailed && req.ActualFlow <= 0 {
			continue
		}
		if req.ActualFlow <= 0 {
			continue
		}
		if t >= req.ScheduledAt && t < req.ScheduledAt+req.Duration {
			sum += req.ReleaseFlow
		}
	}
	return sum
}

// massBalanceAt recomputes per-reach inflow/outflow/loss at time t for the
// quality report. It uses the persisted path of each active request.
func (s *Service) massBalanceAt(ctx context.Context, active []model.DeliveryRequest, reachByID map[string]model.Reach, t int64) []model.QualityResult {
	flows := map[string]int64{}
	for _, req := range active {
		if t < req.ScheduledAt || t >= req.ScheduledAt+req.Duration {
			continue
		}
		ids := store.PathReachIDs(req.PathReaches)
		path := make([]model.Reach, 0, len(ids))
		for _, id := range ids {
			r, ok := reachByID[id]
			if !ok {
				continue
			}
			path = append(path, r)
		}
		prof := hydraulics.Profile(path, req.ActualFlow)
		for i, r := range path {
			flows[r.ID] += prof[i].Upstream
		}
	}
	// Reach order stable.
	ids := make([]string, 0, len(reachByID))
	for id := range reachByID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]model.QualityResult, 0, len(ids))
	for _, id := range ids {
		r := reachByID[id]
		inflow := flows[id]
		loss := hydraulics.LossPerSecond(inflow, r)
		out = append(out, hydraulics.ReachMassBalance(r, inflow, inflow-loss))
	}
	return out
}
