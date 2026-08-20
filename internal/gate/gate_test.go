package gate

import (
	"testing"

	"task134-irrigate/internal/model"
)

func g(maxOpening, minOpening, ramp, coef int64) model.Gate {
	return model.Gate{ID: "g", MaxOpening: maxOpening, MinOpening: minOpening, RampRate: ramp, DischargeCoef: coef}
}

func TestFlowForOpening_Linear(t *testing.T) {
	gt := g(100, 0, 10, 60000)
	if got := FlowForOpening(gt, 100); got != 60000 {
		t.Fatalf("full: want 60000, got %d", got)
	}
	if got := FlowForOpening(gt, 50); got != 30000 {
		t.Fatalf("half: want 30000, got %d", got)
	}
	if got := FlowForOpening(gt, 0); got != 0 {
		t.Fatalf("closed: want 0, got %d", got)
	}
}

func TestOpeningForFlow_Caps(t *testing.T) {
	gt := g(100, 0, 10, 60000)
	op, ok := OpeningForFlow(gt, 30000)
	if !ok || op != 50 {
		t.Fatalf("50%%: want 50 ok, got %d %v", op, ok)
	}
	// 70000 requires >100%% -> capped, not ok.
	op, ok = OpeningForFlow(gt, 70000)
	if ok || op != 100 {
		t.Fatalf("over-cap: want 100 not-ok, got %d %v", op, ok)
	}
}

func TestOpeningForFlow_Ceils(t *testing.T) {
	gt := g(100, 0, 10, 60000)
	// 5000 -> 5000*100/60000 = 8.33 -> ceil 9
	op, _ := OpeningForFlow(gt, 5000)
	if op != 9 {
		t.Fatalf("ceil: want 9, got %d", op)
	}
}

func TestRampSteps(t *testing.T) {
	gt := g(100, 0, 20, 60000)
	if got := RampSteps(gt, 0, 100); got != 5 {
		t.Fatalf("0->100 at 20/s: want 5, got %d", got)
	}
	if got := RampSteps(gt, 30, 30); got != 0 {
		t.Fatalf("no-op: want 0, got %d", got)
	}
}

func TestLeadTime(t *testing.T) {
	gt := g(100, 0, 20, 60000)
	if got := LeadTime(gt, 100); got != 5 {
		t.Fatalf("lead 100: want 5, got %d", got)
	}
}

func TestStateAt_Window(t *testing.T) {
	gt := g(100, 0, 20, 60000)
	// ramp_start = 0, open_at = 5, close_at = 15
	if got := StateAt(gt, 0, 5, 15, 2); got != model.GateOpening {
		t.Fatalf("opening: got %s", got)
	}
	if got := StateAt(gt, 0, 5, 15, 10); got != model.GateOpen {
		t.Fatalf("open: got %s", got)
	}
	if got := StateAt(gt, 0, 5, 15, 16); got != model.GateClosed {
		t.Fatalf("after close ramp: got %s", got)
	}
}
