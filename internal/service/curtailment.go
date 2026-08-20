package service

import (
	"context"
	"fmt"
	"sort"

	"task134-irrigate/internal/canalnet"
	"task134-irrigate/internal/gate"
	"task134-irrigate/internal/hydraulics"
	"task134-irrigate/internal/model"
	"task134-irrigate/internal/priority"
	"task134-irrigate/internal/store"
)

// CurtailInput selects the constrained resource and its available flow.
type CurtailInput struct {
	AvailableFlow int64 `json:"available_flow"` // L/s that can be distributed
}

// RunCurtailment distributes a scarce flow across all active requests by
// prior-appropriation priority: senior rights (lower priority number) are
// fulfilled first; the right at the shortage boundary is partially fulfilled;
// junior rights beyond it are curtailed to zero. Each request's actual_flow,
// release_flow, fulfillment and (if zero) state are updated in one transaction.
func (s *Service) RunCurtailment(ctx context.Context, in CurtailInput) (model.CurtailmentResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	active, err := s.store.ListActiveRequests(ctx)
	if err != nil {
		return model.CurtailmentResult{}, err
	}
	if len(active) == 0 {
		return model.CurtailmentResult{AvailableFlow: in.AvailableFlow}, nil
	}
	reaches, err := s.store.ListReaches(ctx)
	if err != nil {
		return model.CurtailmentResult{}, err
	}
	net, err := canalnet.Build(reaches)
	if err != nil {
		return model.CurtailmentResult{}, err
	}
	// Build demands with priority from the linked water right.
	demands := make([]priority.Demand, 0, len(active))
	rightCache := map[string]model.WaterRight{}
	for _, req := range active {
		wr, err := s.store.GetWaterRight(ctx, req.WaterRightID)
		if err != nil {
			return model.CurtailmentResult{}, err
		}
		rightCache[req.ID] = wr
		demands = append(demands, priority.Demand{
			WaterRightID:  wr.ID,
			Priority:      wr.Priority,
			RequestedFlow: req.RequestedFlow,
		})
	}
	res := priority.Allocate(demands, in.AvailableFlow)

	// Persist per-request updates in one tx.
	err = s.store.WithTx(ctx, func(st *store.Store) error {
		for _, line := range res.Lines {
			// Find the active request for this water right.
			var req model.DeliveryRequest
			for _, a := range active {
				if rightCache[a.ID].ID == line.WaterRightID {
					req = a
					break
				}
			}
			if req.ID == "" {
				continue
			}
			req.ActualFlow = line.ActualFlow
			req.FulfillmentBp = line.FulfillmentBp
			if line.ActualFlow <= 0 {
				req.State = model.StateCurtailed
				req.ReleaseFlow = 0
				req.FulfillmentBp = 0
				if err := st.UpdateDeliveryRequest(ctx, req); err != nil {
					return err
				}
				if err := st.DeleteGateSchedulesForRequest(ctx, req.ID); err != nil {
					return err
				}
				continue
			}
			// Recompute release for the reduced flow.
			ids := store.PathReachIDs(req.PathReaches)
			path := make([]model.Reach, 0, len(ids))
			for _, id := range ids {
				r, ok := net.Reach(id)
				if ok {
					path = append(path, r)
				}
			}
			req.ReleaseFlow = hydraulics.ReleaseFlow(path, req.ActualFlow)
			if err := st.UpdateDeliveryRequest(ctx, req); err != nil {
				return err
			}
			profile := hydraulics.Profile(path, req.ActualFlow)
			gates, err := st.ListGates(ctx)
			if err != nil {
				return err
			}
			gateByID := map[string]model.Gate{}
			for _, g := range gates {
				gateByID[g.ID] = g
			}
			schedules, err := st.ListGateSchedules(ctx, "", req.ID)
			if err != nil {
				return err
			}
			for _, gs := range schedules {
				g, ok := gateByID[gs.GateID]
				if !ok {
					continue
				}
				for i, r := range path {
					if r.FromNode != g.NodeID {
						continue
					}
					target, ok := gate.OpeningForFlow(g, profile[i].Upstream)
					if !ok {
						return fmt.Errorf("%w: gate %s cannot pass curtailed flow", model.ErrCapacity, g.ID)
					}
					gs.TargetOpening = target
					if err := st.UpdateGateSchedule(ctx, gs); err != nil {
						return err
					}
					break
				}
			}
		}
		return nil
	})
	if err != nil {
		return model.CurtailmentResult{}, err
	}
	s.appendEvent(ctx, "curtailment.run", fmt.Sprintf("%d", in.AvailableFlow))
	return res, nil
}

// sortedLines keeps the result stable for JSON output (by priority then id).
func sortedLines(res model.CurtailmentResult) []model.CurtailmentLine {
	out := append([]model.CurtailmentLine(nil), res.Lines...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].WaterRightID < out[j].WaterRightID
	})
	return out
}
