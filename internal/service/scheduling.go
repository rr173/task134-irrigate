package service

import (
	"context"
	"fmt"
	"strings"

	"task134-irrigate/internal/canalnet"
	"task134-irrigate/internal/delivery"
	"task134-irrigate/internal/gate"
	"task134-irrigate/internal/hydraulics"
	"task134-irrigate/internal/idlib"
	"task134-irrigate/internal/model"
	"task134-irrigate/internal/reservoir"
	"task134-irrigate/internal/store"
)

// RequestInput is the submit-delivery payload.
type RequestInput struct {
	WaterRightID  string `json:"water_right_id"`
	RequestedFlow int64  `json:"requested_flow"`
	Duration      int64  `json:"duration"`
	WantStart     int64  `json:"want_start"`
}

// ScheduleResult is returned by SubmitDeliveryRequest.
type ScheduleResult struct {
	Request    model.DeliveryRequest `json:"request"`
	Schedules  []model.GateSchedule  `json:"schedules"`
	Path       []string              `json:"path"`
	ReachFlows []ReachFlowLine       `json:"reach_flows"`
}

// ReachFlowLine reports the per-reach flow contribution of one request.
type ReachFlowLine struct {
	ReachID    string `json:"reach_id"`
	Flow       int64  `json:"flow"`       // L/s entering the reach upstream end
	Loss       int64  `json:"loss"`       // L/s lost in this reach
	Downstream int64  `json:"downstream"` // L/s leaving downstream end
}

// SubmitDeliveryRequest validates, schedules and atomically persists a request.
// It computes the canal path, travel time, conveyance-loss-amplified release,
// per-gate target openings and ramp lead, and rejects when capacity, ramp or
// scheduling lead-time constraints cannot be met.
func (s *Service) SubmitDeliveryRequest(ctx context.Context, in RequestInput) (ScheduleResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	wr, err := s.store.GetWaterRight(ctx, in.WaterRightID)
	if err != nil {
		return ScheduleResult{}, fmt.Errorf("%w: water right %s", model.ErrNotFound, in.WaterRightID)
	}
	if in.RequestedFlow <= 0 || in.Duration <= 0 {
		return ScheduleResult{}, model.ErrBadValue
	}
	now := s.clock.Now()
	if in.WantStart <= now {
		return ScheduleResult{}, model.ErrBadValue
	}
	// Quota: remaining seasonal allocation must cover the requested volume.
	remaining := wr.SeasonalCap - wr.Used
	if remaining < in.RequestedFlow*in.Duration {
		return ScheduleResult{}, model.ErrInsufficientQuota
	}

	turnout, err := s.store.GetTurnout(ctx, wr.TurnoutID)
	if err != nil {
		return ScheduleResult{}, fmt.Errorf("%w: turnout %s", model.ErrNotFound, wr.TurnoutID)
	}

	// Build network and find the reservoir -> turnout reach path.
	net, reaches, err := s.buildNetwork(ctx)
	if err != nil {
		return ScheduleResult{}, err
	}
	path, err := net.FindPath(canalnet.ReservoirOutletNode, turnout.ReachID)
	if err != nil {
		return ScheduleResult{}, err
	}
	travelTime := hydraulics.TravelTime(path)
	openAt := in.WantStart - travelTime
	if openAt < now {
		return ScheduleResult{}, model.ErrTooLate
	}
	releaseFlow := hydraulics.ReleaseFlow(path, in.RequestedFlow)
	prof := hydraulics.Profile(path, in.RequestedFlow)

	// Capacity: each path reach's upstream flow plus already-active flow must fit.
	activeReaches, err := s.reservedReachFlows(ctx, openAt, openAt+in.Duration)
	if err != nil {
		return ScheduleResult{}, err
	}
	for i, r := range path {
		used := activeReaches[r.ID]
		if prof[i].Upstream+used > r.Capacity {
			return ScheduleResult{}, fmt.Errorf("%w: reach %s flow %d+%d > cap %d", model.ErrCapacity, r.ID, prof[i].Upstream, used, r.Capacity)
		}
	}

	// Reservoir release limit.
	resList, err := s.store.ListReservoirs(ctx)
	if err != nil {
		return ScheduleResult{}, err
	}
	if len(resList) == 0 {
		return ScheduleResult{}, fmt.Errorf("%w: no reservoir", model.ErrNotFound)
	}
	res := resList[0]
	if !reservoir.CanRelease(res, releaseFlow) {
		return ScheduleResult{}, fmt.Errorf("%w: release %d > max %d", model.ErrCapacity, releaseFlow, res.MaxReleaseRate)
	}

	// Per-gate target openings and ramp lead. A gate at node N controls the
	// flow entering the reach whose from_node is N.
	gates, err := s.store.ListGates(ctx)
	if err != nil {
		return ScheduleResult{}, err
	}
	byNode := gatesByNode(gates)
	var schedules []model.GateSchedule
	rampStart := openAt // gate must be fully open by openAt; ramp begins earlier
	closeAt := openAt + in.Duration
	nodeFlow := map[string]int64{}
	for i, r := range path {
		nodeFlow[r.FromNode] = prof[i].Upstream // upstream flow of reach r enters at r.FromNode
	}
	_ = reaches
	for _, r := range path {
		gs, exists := byNode[r.FromNode]
		if !exists {
			continue
		}
		flow := nodeFlow[r.FromNode]
		for _, g := range gs {
			target, ok := gate.OpeningForFlow(g, flow)
			if !ok {
				return ScheduleResult{}, fmt.Errorf("%w: gate %s cannot pass flow %d", model.ErrCapacity, g.ID, flow)
			}
			lead := gate.LeadTime(g, target)
			rs := openAt - lead
			if rs < now {
				return ScheduleResult{}, fmt.Errorf("%w: gate %s ramp lead %d ends before now", model.ErrTooLate, g.ID, lead)
			}
			if rs < rampStart {
				rampStart = rs
			}
			schedules = append(schedules, model.GateSchedule{
				ID: idlib.New("gs"), RequestID: "", GateID: g.ID,
				OpenAt: openAt, CloseAt: closeAt, TargetOpening: target,
			})
		}
	}

	req := model.DeliveryRequest{
		ID:            idlib.New("req"),
		WaterRightID:  in.WaterRightID,
		RequestedFlow: in.RequestedFlow,
		Duration:      in.Duration,
		WantStart:     in.WantStart,
		State:         model.StateScheduled,
		ActualFlow:    in.RequestedFlow,
		FulfillmentBp: 10000,
		ReleaseFlow:   releaseFlow,
		ArrivalAt:     in.WantStart, // openAt + travelTime == wantStart
		ScheduledAt:   openAt,
		RampStart:     rampStart,
		TravelTime:    travelTime,
		PathReaches:   joinPath(pathIDs(path)),
	}
	for i := range schedules {
		schedules[i].RequestID = req.ID
	}

	// Persist atomically: request + schedules + event + capacity reservation is
	// implied (capacity is recomputed from active requests, so committing the
	// scheduled request is the reservation).
	err = s.store.WithTx(ctx, func(st *store.Store) error {
		if err := st.InsertDeliveryRequest(ctx, req); err != nil {
			return err
		}
		for _, gs := range schedules {
			if err := st.InsertGateSchedule(ctx, gs); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ScheduleResult{}, err
	}

	s.appendEvent(ctx, "request.submit", req.ID)

	rfl := make([]ReachFlowLine, len(path))
	for i, r := range path {
		rfl[i] = ReachFlowLine{ReachID: r.ID, Flow: prof[i].Upstream, Loss: prof[i].Loss, Downstream: prof[i].Downstream}
	}
	return ScheduleResult{Request: req, Schedules: schedules, Path: pathIDs(path), ReachFlows: rfl}, nil
}

// ListDeliveryRequests returns all requests.
func (s *Service) ListDeliveryRequests(ctx context.Context) ([]model.DeliveryRequest, error) {
	return s.store.ListDeliveryRequests(ctx)
}

// GetDeliveryRequest returns a request by id.
func (s *Service) GetDeliveryRequest(ctx context.Context, id string) (model.DeliveryRequest, error) {
	return s.store.GetDeliveryRequest(ctx, id)
}

// ConfirmDelivery settles a DELIVERING request: the farmer acknowledges receipt
// of the contracted volume and the engine writes the delivery record and
// increments the water right's used quota.
func (s *Service) ConfirmDelivery(ctx context.Context, id string) (model.DeliveryRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, err := s.store.GetDeliveryRequest(ctx, id)
	if err != nil {
		return model.DeliveryRecord{}, err
	}
	if req.State != model.StateDelivering {
		return model.DeliveryRecord{}, fmt.Errorf("%w: confirm requires DELIVERING, got %s", model.ErrStateConflict, req.State)
	}
	rec := settle(req)
	err = s.store.WithTx(ctx, func(st *store.Store) error {
		req.State = model.StateCompleted
		if err := st.UpdateDeliveryRequest(ctx, req); err != nil {
			return err
		}
		if err := st.UpsertDeliveryRecord(ctx, rec); err != nil {
			return err
		}
		return st.AddUsed(ctx, req.WaterRightID, rec.Delivered)
	})
	if err != nil {
		return model.DeliveryRecord{}, err
	}
	s.appendEvent(ctx, "request.confirm", id)
	return rec, nil
}

// CancelRequest transitions a non-terminal request to CANCELLED and removes its
// gate schedules so its capacity is freed.
func (s *Service) CancelRequest(ctx context.Context, id string) (model.DeliveryRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, err := s.store.GetDeliveryRequest(ctx, id)
	if err != nil {
		return model.DeliveryRequest{}, err
	}
	if delivery.Terminal(req.State) {
		return model.DeliveryRequest{}, fmt.Errorf("%w: cannot cancel %s", model.ErrStateConflict, req.State)
	}
	err = s.store.WithTx(ctx, func(st *store.Store) error {
		req.State = model.StateCancelled
		if err := st.UpdateDeliveryRequest(ctx, req); err != nil {
			return err
		}
		return st.DeleteGateSchedulesForRequest(ctx, id)
	})
	if err != nil {
		return model.DeliveryRequest{}, err
	}
	s.appendEvent(ctx, "request.cancel", id)
	return req, nil
}

// settle computes the delivery record for a completed/confirmed request.
// delivered = actual_flow * duration; losses = (release - actual) * duration.
func settle(req model.DeliveryRequest) model.DeliveryRecord {
	delivered := req.ActualFlow * req.Duration
	losses := (req.ReleaseFlow - req.ActualFlow) * req.Duration
	if losses < 0 {
		losses = 0
	}
	return model.DeliveryRecord{
		ID:            idlib.New("rec"),
		RequestID:     req.ID,
		Delivered:     delivered,
		Losses:        losses,
		StartAt:       req.ArrivalAt,
		EndAt:         req.ArrivalAt + req.Duration,
		FulfillmentBp: req.FulfillmentBp,
	}
}

// activeReachFlows sums, per reach id, the upstream flow contribution of every
// active request at time t. Used for capacity checks at submit time.
func (s *Service) activeReachFlows(ctx context.Context, t int64) (map[string]int64, error) {
	active, err := s.store.ListActiveRequests(ctx)
	if err != nil {
		return nil, err
	}
	if len(active) == 0 {
		return map[string]int64{}, nil
	}
	reaches, err := s.store.ListReaches(ctx)
	if err != nil {
		return nil, err
	}
	net, err := canalnet.Build(reaches)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, req := range active {
		// A request contributes flow only while its gate is open
		// [scheduled_at, close_at]. close_at = scheduled_at + duration.
		if t < req.ScheduledAt || t >= req.ScheduledAt+req.Duration {
			continue
		}
		ids := store.PathReachIDs(req.PathReaches)
		path := make([]model.Reach, 0, len(ids))
		for _, id := range ids {
			r, ok := net.Reach(id)
			if !ok {
				continue
			}
			path = append(path, r)
		}
		prof := hydraulics.Profile(path, req.ActualFlow)
		for i, r := range path {
			out[r.ID] += prof[i].Upstream
		}
	}
	return out, nil
}

// reservedReachFlows sums requests whose release windows overlap [start,end).
// Scheduling must reserve future capacity as well as capacity already flowing
// at the current clock instant.
func (s *Service) reservedReachFlows(ctx context.Context, start, end int64) (map[string]int64, error) {
	requests, err := s.store.ListDeliveryRequests(ctx)
	if err != nil {
		return nil, err
	}
	reaches, err := s.store.ListReaches(ctx)
	if err != nil {
		return nil, err
	}
	net, err := canalnet.Build(reaches)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, req := range requests {
		if !req.State.IsActive() || req.ActualFlow <= 0 {
			continue
		}
		reqStart := req.ScheduledAt
		reqEnd := req.ScheduledAt + req.Duration
		if reqStart >= end || reqEnd <= start {
			continue
		}
		ids := store.PathReachIDs(req.PathReaches)
		path := make([]model.Reach, 0, len(ids))
		for _, id := range ids {
			r, ok := net.Reach(id)
			if !ok {
				continue
			}
			path = append(path, r)
		}
		prof := hydraulics.Profile(path, req.ActualFlow)
		for i, r := range path {
			out[r.ID] += prof[i].Upstream
		}
	}
	return out, nil
}

func pathIDs(path []model.Reach) []string {
	out := make([]string, len(path))
	for i, r := range path {
		out[i] = r.ID
	}
	return out
}

// joinPath is the store-facing comma form; kept here to avoid an import of
// strings in service.go.
func joinPathPath(ids []string) string { return strings.Join(ids, ",") }

// pathReachesToIDs is an alias used in reports; delegates to store.PathReachIDs.
func pathReachesToIDs(s string) []string { return store.PathReachIDs(s) }
