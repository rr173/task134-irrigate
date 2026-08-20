package priority

import (
	"testing"
)

func TestAllocate_SeniorFullJuniorCurtailed(t *testing.T) {
	d := []Demand{
		{WaterRightID: "a", Priority: 1, RequestedFlow: 5000},
		{WaterRightID: "b", Priority: 2, RequestedFlow: 5000},
	}
	res := Allocate(d, 6000)
	if len(res.Lines) != 2 {
		t.Fatalf("lines: want 2, got %d", len(res.Lines))
	}
	if res.Lines[0].WaterRightID != "a" || res.Lines[0].ActualFlow != 5000 || res.Lines[0].FulfillmentBp != 10000 {
		t.Fatalf("senior not full: %+v", res.Lines[0])
	}
	if res.Lines[1].ActualFlow != 1000 || res.Lines[1].FulfillmentBp >= 10000 {
		t.Fatalf("junior partial wrong: %+v", res.Lines[1])
	}
}

func TestAllocate_JuniorZeroWhenNothingLeft(t *testing.T) {
	d := []Demand{
		{WaterRightID: "a", Priority: 1, RequestedFlow: 6000},
		{WaterRightID: "b", Priority: 2, RequestedFlow: 5000},
	}
	res := Allocate(d, 6000)
	if res.Lines[1].ActualFlow != 0 || res.Lines[1].FulfillmentBp != 0 {
		t.Fatalf("junior should be zero: %+v", res.Lines[1])
	}
	if !res.Lines[1].Curtailed {
		t.Fatalf("junior should be curtailed")
	}
}

func TestAllocate_FullSatisfaction(t *testing.T) {
	d := []Demand{
		{WaterRightID: "a", Priority: 1, RequestedFlow: 3000},
		{WaterRightID: "b", Priority: 2, RequestedFlow: 3000},
	}
	res := Allocate(d, 10000)
	for _, l := range res.Lines {
		if l.FulfillmentBp != 10000 {
			t.Fatalf("expected full, got %+v", l)
		}
	}
}

func TestAllocate_StableTieOrder(t *testing.T) {
	d := []Demand{
		{WaterRightID: "b", Priority: 1, RequestedFlow: 1000},
		{WaterRightID: "a", Priority: 1, RequestedFlow: 1000},
	}
	res := Allocate(d, 1000)
	// Tie at priority 1: input order b then a; b served first.
	if res.Lines[0].WaterRightID != "b" || res.Lines[0].ActualFlow != 1000 {
		t.Fatalf("tie order wrong: %+v", res.Lines[0])
	}
	if res.Lines[1].ActualFlow != 0 {
		t.Fatalf("second should be curtailed: %+v", res.Lines[1])
	}
}
