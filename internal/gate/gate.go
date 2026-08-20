// Package gate models the gate opening <-> flow relationship and the ramp-rate
// constraint. A gate's flow at opening O (0-100) is discharge_coef * O / 100.
// The ramp rate limits how quickly the opening may change; reaching a target
// from zero takes ceil(target / ramp_rate) seconds, which the scheduler treats
// as mandatory lead time before the gate is fully open.
package gate

import (
	"task134-irrigate/internal/fixed"
	"task134-irrigate/internal/model"
)

// FlowForOpening returns the discharge (L/s) through g at opening O.
func FlowForOpening(g model.Gate, opening int64) int64 {
	if opening <= 0 || g.DischargeCoef <= 0 {
		return 0
	}
	if opening >= g.MaxOpening {
		opening = g.MaxOpening
	}
	// flow = discharge_coef * opening / 100
	return fixed.RoundHalfUp(g.DischargeCoef*opening, 100)
}

// OpeningForFlow returns the target opening (0-100) needed to pass flow, and
// whether that opening fits within the gate's max opening. When flow requires
// an opening above max, returns max and ok=false.
func OpeningForFlow(g model.Gate, flow int64) (opening int64, ok bool) {
	if flow <= 0 {
		return g.MinOpening, true
	}
	if g.DischargeCoef <= 0 {
		return g.MaxOpening, false
	}
	// opening = flow * 100 / discharge_coef, ceiling so we never under-deliver.
	opening = fixed.CeilDiv(flow*100, g.DischargeCoef)
	if opening < g.MinOpening {
		opening = g.MinOpening
	}
	if opening > g.MaxOpening {
		return g.MaxOpening, false
	}
	return opening, true
}

// RampSteps returns the number of whole seconds needed for g to move from
// current to target at its ramp rate, ceil(|target-current|/ramp_rate).
func RampSteps(g model.Gate, current, target int64) int64 {
	if g.RampRate <= 0 {
		// No ramp limit: instant (0 seconds of lead). Guard against div-by-zero.
		return 0
	}
	diff := target - current
	if diff < 0 {
		diff = -diff
	}
	return fixed.CeilDiv(diff, g.RampRate)
}

// LeadTime is the ramp-up lead in seconds from a closed gate (opening=0) to
// target. The scheduler must start the gate this many seconds before open_at.
func LeadTime(g model.Gate, target int64) int64 {
	return RampSteps(g, 0, target)
}

// StateAt returns the derived gate state given the schedule window and the
// current clock. OPENING during [rampStart, openAt), OPEN during [openAt,
// closeAt), CLOSING during [closeAt, closeAt+ramp), else CLOSED.
func StateAt(g model.Gate, rampStart, openAt, closeAt, now int64) model.GateState {
	steps := LeadTime(g, closeAt) // legacy window helper without a target opening
	closeEnd := closeAt + steps
	switch {
	case now >= openAt && now < closeAt:
		return model.GateOpen
	case now >= rampStart && now < openAt:
		return model.GateOpening
	case now >= closeAt && now < closeEnd:
		return model.GateClosing
	default:
		return model.GateClosed
	}
}

// StateAtTarget derives a gate state when the scheduled target opening is
// known. Closing then uses the same number of ramp steps that was required to
// reach that target, rather than treating the close timestamp as an opening.
func StateAtTarget(g model.Gate, rampStart, openAt, closeAt, targetOpening, now int64) model.GateState {
	steps := LeadTime(g, targetOpening)
	closeEnd := closeAt + steps
	switch {
	case now >= openAt && now < closeAt:
		return model.GateOpen
	case now >= rampStart && now < openAt:
		return model.GateOpening
	case now >= closeAt && now < closeEnd:
		return model.GateClosing
	default:
		return model.GateClosed
	}
}
