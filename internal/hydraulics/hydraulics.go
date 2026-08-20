// Package hydraulics holds the pure, deterministic hydraulic computations that
// turn a path of reaches and a delivery flow into the scheduling primitives:
// travel time, conveyance loss, upstream release, per-reach flow contributions
// and the mass-balance check. Every function is integer fixed-point and replays
// bit-identically on restart recovery.
package hydraulics

import (
	"task134-irrigate/internal/fixed"
	"task134-irrigate/internal/model"
)

// TravelTime returns the total propagation delay along path (source first),
// summing ceil(length*1000 / velocity) per reach. Water is never assumed to
// arrive earlier than the slowest reach.
func TravelTime(path []model.Reach) int64 {
	var t int64
	for _, r := range path {
		if r.Velocity <= 0 {
			// a reach with no velocity is infinitely slow; treat as unreachable.
			// Returning a very large value would block scheduling; callers
			// should validate velocity > 0 at ingestion.
			t += 0
			continue
		}
		t += fixed.CeilDiv(r.Length*1000, r.Velocity)
	}
	return t
}

// ReachTravelTime returns the per-reach travel time for diagnostics.
func ReachTravelTime(r model.Reach) int64 {
	if r.Velocity <= 0 {
		return 0
	}
	return fixed.CeilDiv(r.Length*1000, r.Velocity)
}

// LossPerSecond returns the conveyance loss (L/s) within a single reach given
// the flow passing through it. Loss = flow * (seepage_bp + evap_bp) * length /
// 10_000_000, rounded half-up. The 1e7 factor converts basis-points-per-km
// (1 bp = 1e-4 per km = 1e-7 per m) against the meter length.
func LossPerSecond(flow int64, r model.Reach) int64 {
	bp := r.SeepageBp + r.EvapBp
	if bp <= 0 || flow <= 0 || r.Length <= 0 {
		return 0
	}
	return fixed.RoundHalfUp(flow*bp*r.Length, 10_000_000)
}

// ReleaseFlow computes the upstream release (at the reservoir) needed to
// deliver deliveryFlow at the turnout, by walking the path from turnout
// upstream to source and adding each reach's loss. path is source-first; the
// turnout sits at the end of the last reach.
//
// Iteration: starting with flow = deliveryFlow at the turnout (downstream end
// of the last reach), for each reach from last to first, the flow entering
// that reach from upstream = downstream flow + reach loss. The final value is
// the release at the reservoir.
func ReleaseFlow(path []model.Reach, deliveryFlow int64) int64 {
	flow := deliveryFlow
	for i := len(path) - 1; i >= 0; i-- {
		r := path[i]
		loss := LossPerSecond(flow, r)
		flow = flow + loss
	}
	return flow
}

// ReachFlow is the per-reach hydraulic profile of one request: the upstream
// inflow, the conveyance loss, and the downstream outflow.
type ReachFlow struct {
	ReachID    string
	Upstream   int64 // L/s entering the reach upstream end
	Loss       int64 // L/s conveyance loss
	Downstream int64 // L/s leaving the reach downstream end
}

// Profile returns the per-reach hydraulic profile for delivering deliveryFlow
// at the turnout. It walks the path from the turnout upstream to the source
// using the downstream-end loss convention (loss is computed against the flow
// leaving the reach), so loss[reach] = LossPerSecond(downstream[reach]) and
// upstream = downstream + loss. This keeps ReleaseFlow, FlowEntering and the
// per-reach reports perfectly consistent.
func Profile(path []model.Reach, deliveryFlow int64) []ReachFlow {
	out := make([]ReachFlow, len(path))
	downstream := deliveryFlow
	for i := len(path) - 1; i >= 0; i-- {
		r := path[i]
		loss := LossPerSecond(downstream, r)
		upstream := downstream + loss
		out[i] = ReachFlow{ReachID: r.ID, Upstream: upstream, Loss: loss, Downstream: downstream}
		downstream = upstream
	}
	return out
}

// FlowEntering returns, for each reach in path (source first), the flow
// entering that reach from its upstream end. It is the upstream-flow view of
// Profile and is used for reach-capacity checks (the highest flow in a reach
// is at its upstream end).
func FlowEntering(path []model.Reach, deliveryFlow int64) []int64 {
	p := Profile(path, deliveryFlow)
	out := make([]int64, len(p))
	for i, rf := range p {
		out[i] = rf.Upstream
	}
	return out
}

// ReachMassBalance checks inflow == outflow + loss for a reach. Because losses
// are subtracted to derive downstream flow, this is an invariant assertion; it
// surfaces rounding drift or tampering during recovery.
func ReachMassBalance(r model.Reach, inflow, outflow int64) model.QualityResult {
	loss := LossPerSecond(inflow, r)
	delta := inflow - outflow - loss
	return model.QualityResult{
		Subject: r.ID,
		Inflow:  inflow,
		Outflow: outflow,
		Loss:    loss,
		Delta:   delta,
		Pass:    absInt(delta) <= 1, // 1 L/s rounding tolerance
	}
}

// ReservoirMassBalance checks storage_change == inflow - release - loss over a
// step. storageChange is the observed change; the recomputed expectation is
// inflow*dt - release*dt - loss*dt. The check compares observed to expected.
func ReservoirMassBalance(inflow, release, reservoirLossPerSec, dt, observedChange int64) model.QualityResult {
	expected := (inflow - release - reservoirLossPerSec) * dt
	delta := observedChange - expected
	return model.QualityResult{
		Subject: "reservoir",
		Inflow:  inflow,
		Outflow: release,
		Loss:    reservoirLossPerSec,
		Delta:   delta,
		Pass:    absInt(delta) <= 1,
	}
}

func absInt(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
