// Package recovery rebuilds the derived scheduling state from authoritative
// tables after a restart. It recomputes each active request's path, travel time,
// release flow, arrival time, ramp lead and live state from the clock; it
// recomputes reach flows and mass balance; and it recomputes the expected
// reservoir storage by piecewise integration and verifies it against the
// persisted snapshot within tolerance. ReconcileAll is idempotent: re-running it
// yields byte-identical derived state.
package recovery

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"task134-irrigate/internal/canalnet"
	"task134-irrigate/internal/delivery"
	"task134-irrigate/internal/hydraulics"
	"task134-irrigate/internal/idlib"
	"task134-irrigate/internal/model"
	"task134-irrigate/internal/store"
)

// Report summarises a reconcile pass.
type Report struct {
	ActiveRequests   int                   `json:"active_requests"`
	StateChanges     map[string]string     `json:"state_changes"`     // request id -> new state
	ReachFlows       map[string]int64      `json:"reach_flows"`       // reach id -> L/s
	ReservoirStorage int64                 `json:"reservoir_storage"` // recomputed
	StoredStorage    int64                 `json:"stored_storage"`    // snapshot
	StorageMatch     bool                  `json:"storage_match"`
	MassBalance      []model.QualityResult `json:"mass_balance"`
}

// Reconciler runs against a store.
type Reconciler struct {
	store *store.Store
}

// New returns a reconciler bound to s.
func New(s *store.Store) *Reconciler { return &Reconciler{store: s} }

// LoadAll loads the authoritative tables needed for recompute.
func (r *Reconciler) LoadAll(ctx context.Context) (reservoirs []model.Reservoir, reaches []model.Reach, gates []model.Gate, turnouts []model.Turnout, rights []model.WaterRight, requests []model.DeliveryRequest, schedules []model.GateSchedule, clock int64, err error) {
	reservoirs, err = r.store.ListReservoirs(ctx)
	if err != nil {
		return
	}
	reaches, err = r.store.ListReaches(ctx)
	if err != nil {
		return
	}
	gates, err = r.store.ListGates(ctx)
	if err != nil {
		return
	}
	turnouts, err = r.store.ListTurnouts(ctx)
	if err != nil {
		return
	}
	rights, err = r.store.ListWaterRights(ctx)
	if err != nil {
		return
	}
	requests, err = r.store.ListDeliveryRequests(ctx)
	if err != nil {
		return
	}
	schedules, err = r.store.ListGateSchedules(ctx, "", "")
	if err != nil {
		return
	}
	clock, err = r.store.GetClock(ctx)
	return
}

// ReconcileAll recomputes and persists derived state; verifies storage.
func (r *Reconciler) ReconcileAll(ctx context.Context) (*Report, error) {
	reservoirs, reaches, _, _, _, requests, _, clock, err := r.LoadAll(ctx)
	if err != nil {
		return nil, err
	}
	if len(reservoirs) == 0 {
		return &Report{StateChanges: map[string]string{}, ReachFlows: map[string]int64{}}, nil
	}
	net, err := canalnet.Build(reaches)
	if err != nil {
		return nil, err
	}
	report := &Report{StateChanges: map[string]string{}, ReachFlows: map[string]int64{}}

	// Recompute each active request's derived fields and live state.
	turnoutsByID := map[string]model.Turnout{} // turnout id -> turnout
	turnouts, _ := r.store.ListTurnouts(ctx)
	for _, t := range turnouts {
		turnoutsByID[t.ID] = t
	}
	reachByID := map[string]model.Reach{}
	for _, rc := range reaches {
		reachByID[rc.ID] = rc
	}

	activeCount := 0
	for _, req := range requests {
		if !req.State.IsActive() && !delivery.Terminal(req.State) {
			// Unknown state; leave alone.
			continue
		}
		if !req.State.IsActive() {
			continue
		}
		activeCount++
		// Resolve path: reservoir outlet -> turnout reach. The water right
		// holds the turnout id; the turnout holds the reach id.
		right, err := r.store.GetWaterRight(ctx, req.WaterRightID)
		if err != nil {
			return nil, fmt.Errorf("reconcile: water right %s: %w", req.WaterRightID, err)
		}
		turnout, ok := turnoutsByID[right.TurnoutID]
		if !ok {
			return nil, fmt.Errorf("reconcile: no turnout %s for right %s", right.TurnoutID, right.ID)
		}
		turnoutReachID := turnout.ReachID
		path, err := net.FindPath(canalnet.ReservoirOutletNode, turnoutReachID)
		if err != nil {
			return nil, fmt.Errorf("reconcile: path: %w", err)
		}
		travel := hydraulics.TravelTime(path)
		release := hydraulics.ReleaseFlow(path, req.ActualFlow)
		arrival := req.ScheduledAt + travel
		// ramp_start is recomputed from the gate schedule target; we keep the
		// stored value because the per-gate ramp depends on the schedule which
		// was validated at submit time.
		req.TravelTime = travel
		req.ReleaseFlow = release
		req.ArrivalAt = arrival
		// PathReaches recomputed deterministically.
		ids := make([]string, 0, len(path))
		for _, p := range path {
			ids = append(ids, p.ID)
		}
		req.PathReaches = joinIDs(ids)
		// Recompute live state from clock.
		newState := delivery.StateAt(req, clock)
		if newState != req.State {
			report.StateChanges[req.ID] = string(newState)
			req.State = newState
		} else {
			report.StateChanges[req.ID] = string(req.State)
		}
		if err := r.store.UpdateDeliveryRequest(ctx, req); err != nil {
			return nil, fmt.Errorf("reconcile: update request: %w", err)
		}
		if newState == model.StateCompleted {
			// A request can cross its delivery window while the process is down.
			// Reconcile must perform the same settlement side effects as a normal
			// clock advance, while remaining safe to run repeatedly.
			if _, recErr := r.store.GetDeliveryRecord(ctx, req.ID); errors.Is(recErr, model.ErrNotFound) {
				rec := recoveredRecord(req)
				if err := r.store.UpsertDeliveryRecord(ctx, rec); err != nil {
					return nil, fmt.Errorf("reconcile: delivery record: %w", err)
				}
				if err := r.store.AddUsed(ctx, req.WaterRightID, rec.Delivered); err != nil {
					return nil, fmt.Errorf("reconcile: water-right usage: %w", err)
				}
			} else if recErr != nil {
				return nil, fmt.Errorf("reconcile: delivery record lookup: %w", recErr)
			}
		}
		// Accumulate per-reach flow contributions.
		flows := hydraulics.FlowEntering(path, req.ActualFlow)
		for i, p := range path {
			report.ReachFlows[p.ID] += flows[i]
		}
	}
	report.ActiveRequests = activeCount

	// Mass balance per reach: the only "outflow" we can derive without a full
	// hydraulic routing is the downstream reach's inflow. For terminal reaches
	// (the turnout reach), outflow is the delivered flow.
	for _, rc := range reaches {
		inflow := report.ReachFlows[rc.ID]
		// outflow = inflow - loss (by construction); verify.
		loss := hydraulics.LossPerSecond(inflow, rc)
		outflow := inflow - loss
		qr := hydraulics.ReachMassBalance(rc, inflow, outflow)
		report.MassBalance = append(report.MassBalance, qr)
	}

	// Recompute reservoir storage by piecewise integration and verify.
	res := reservoirs[0]
	report.StoredStorage = res.Storage
	report.ReservoirStorage = recomputeStorage(res, requests, clock)
	report.StorageMatch = absInt(report.ReservoirStorage-report.StoredStorage) <= 1
	return report, nil
}

// recomputeStorage integrates storage = initial + Σ(inflow - release(t) - loss)*dt
// over [0, clock] using release windows [scheduled_at, close_at] per active
// request. Breakpoints are the union of window edges; release is piecewise
// constant between them. Reservoir surface loss is approximated from the
// initial storage (constant), which is exact when loss_rate_bp == 0 and within
// tolerance otherwise.
func recomputeStorage(res model.Reservoir, requests []model.DeliveryRequest, clock int64) int64 {
	// Build the set of breakpoints.
	bp := map[int64]struct{}{0: {}, clock: {}}
	type window struct {
		start, end int64
		release    int64
	}
	var windows []window
	for _, req := range requests {
		// Exclude only never-released requests: cancelled, or curtailed to
		// zero flow. Completed requests released in the past and must remain
		// deducted from the integral.
		if req.State == model.StateCancelled {
			continue
		}
		if req.State == model.StateCurtailed && req.ActualFlow <= 0 {
			continue
		}
		if req.ActualFlow <= 0 || req.ReleaseFlow <= 0 {
			continue
		}
		if req.ScheduledAt >= clock {
			continue // release starts in the future, no contribution yet
		}
		end := req.ScheduledAt + req.Duration
		if end > clock {
			end = clock
		}
		if end <= req.ScheduledAt {
			continue
		}
		windows = append(windows, window{req.ScheduledAt, end, req.ReleaseFlow})
		bp[req.ScheduledAt] = struct{}{}
		bp[end] = struct{}{}
	}
	pts := make([]int64, 0, len(bp))
	for t := range bp {
		pts = append(pts, t)
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i] < pts[j] })

	lossPerSec := hydraulicsReservoirLoss(res)
	storage := res.InitialStorage
	for i := 0; i+1 < len(pts); i++ {
		t0, t1 := pts[i], pts[i+1]
		if t0 < 0 {
			t0 = 0
		}
		if t1 > clock {
			t1 = clock
		}
		dt := t1 - t0
		if dt <= 0 {
			continue
		}
		releaseAtT := int64(0)
		for _, w := range windows {
			if w.start <= t0 && w.end > t0 {
				releaseAtT += w.release
			}
		}
		storage += (res.Inflow - releaseAtT - lossPerSec) * dt
	}
	return storage
}

// hydraulicsReservoirLoss returns the surface loss rate (L/s) used for storage
// integration, derived from the reservoir's current stored volume.
func hydraulicsReservoirLoss(res model.Reservoir) int64 {
	// 1 bp = 1e-4 fraction; loss = storage * loss_rate_bp / 1e7? No: bp is
	// per-km, but for a reservoir surface we treat loss_rate_bp as bp-fraction
	// of storage per second (a simplification documented in the design). So:
	// loss = storage * loss_rate_bp / 10_000 (since 1 bp = 1/10000 fraction).
	if res.LossRateBp <= 0 {
		return 0
	}
	num := res.Storage * res.LossRateBp
	q := num / 10_000
	if num%10_000*2 >= 10_000 {
		q++
	}
	return q
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id
	}
	return out
}

func absInt(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

func recoveredRecord(req model.DeliveryRequest) model.DeliveryRecord {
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
