// Package delivery defines the request lifecycle state machine and the legal
// transitions. Side effects (persistence, capacity reservation) live in the
// service layer; this package keeps the transition table and validation.
package delivery

import "task134-irrigate/internal/model"

// transitions is the allowed successor map.
var transitions = map[model.RequestState]map[model.RequestState]struct{}{
	model.StateRequested: {
		model.StateScheduled: {},
		model.StateCancelled: {},
	},
	model.StateScheduled: {
		model.StateReleasing: {},
		model.StateCancelled: {},
		model.StateCurtailed: {},
	},
	model.StateReleasing: {
		model.StateDelivering: {},
		model.StateCancelled:  {},
		model.StateCurtailed:  {},
		model.StateCompleted:  {},
	},
	model.StateDelivering: {
		model.StateCompleted: {},
		model.StateCurtailed: {},
		model.StateCancelled: {},
	},
}

// CanTransition reports whether moving from -> to is legal.
func CanTransition(from, to model.RequestState) bool {
	if from == to {
		return true
	}
	set, ok := transitions[from]
	if !ok {
		return false
	}
	_, ok = set[to]
	return ok
}

// Terminal reports whether the state is a final resting state.
func Terminal(s model.RequestState) bool {
	switch s {
	case model.StateCompleted, model.StateCurtailed, model.StateCancelled:
		return true
	}
	return false
}

// StateAt computes the state a request should be in at clock time now, given
// its schedule. This is the deterministic recovery primitive: from authoritative
// open_at, arrival_at, duration and the clock, derive the live state.
//
//   - now < ramp_start   -> SCHEDULED (still ramping lead, not yet releasing)
//   - ramp_start<=now<open_at -> SCHEDULED (gate opening, water not yet released at full)
//   - open_at<=now<arrival_at -> RELEASING (water in transit)
//   - arrival_at<=now<arrival_at+duration -> DELIVERING
//   - now>=arrival_at+duration -> COMPLETED
//
// curtailment/cancel override this and are returned as-is by the caller.
func StateAt(req model.DeliveryRequest, now int64) model.RequestState {
	switch req.State {
	case model.StateCompleted, model.StateCurtailed, model.StateCancelled:
		return req.State
	}
	switch {
	case now < req.ScheduledAt:
		return model.StateScheduled
	case now < req.ArrivalAt:
		return model.StateReleasing
	case now < req.ArrivalAt+req.Duration:
		return model.StateDelivering
	default:
		return model.StateCompleted
	}
}
