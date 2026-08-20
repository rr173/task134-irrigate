package delivery

import (
	"testing"

	"task134-irrigate/internal/model"
)

func TestCanTransition(t *testing.T) {
	cases := []struct {
		from, to model.RequestState
		want      bool
	}{
		{model.StateRequested, model.StateScheduled, true},
		{model.StateScheduled, model.StateReleasing, true},
		{model.StateReleasing, model.StateDelivering, true},
		{model.StateDelivering, model.StateCompleted, true},
		{model.StateRequested, model.StateDelivering, false},
		{model.StateScheduled, model.StateDelivering, false},
		{model.StateCompleted, model.StateDelivering, false},
		{model.StateCompleted, model.StateCompleted, true},
	}
	for _, c := range cases {
		if got := CanTransition(c.from, c.to); got != c.want {
			t.Errorf("CanTransition(%s,%s) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}

func TestTerminal(t *testing.T) {
	terminal := []model.RequestState{model.StateCompleted, model.StateCurtailed, model.StateCancelled}
	for _, s := range terminal {
		if !Terminal(s) {
			t.Errorf("%s should be terminal", s)
		}
	}
	for _, s := range []model.RequestState{model.StateRequested, model.StateScheduled, model.StateReleasing, model.StateDelivering} {
		if Terminal(s) {
			t.Errorf("%s should not be terminal", s)
		}
	}
}

func TestStateAt_FromClock(t *testing.T) {
	req := model.DeliveryRequest{
		State:       model.StateScheduled,
		ScheduledAt: 100,
		ArrivalAt:   150,
		Duration:    50,
	}
	if got := StateAt(req, 50); got != model.StateScheduled {
		t.Errorf("before open: got %s", got)
	}
	if got := StateAt(req, 120); got != model.StateReleasing {
		t.Errorf("in transit: got %s", got)
	}
	if got := StateAt(req, 160); got != model.StateDelivering {
		t.Errorf("delivering: got %s", got)
	}
	if got := StateAt(req, 300); got != model.StateCompleted {
		t.Errorf("completed: got %s", got)
	}
}

func TestStateAt_PreservesTerminal(t *testing.T) {
	req := model.DeliveryRequest{State: model.StateCompleted}
	if got := StateAt(req, 9999); got != model.StateCompleted {
		t.Errorf("terminal preserved: got %s", got)
	}
}
