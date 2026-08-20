package service

import (
	"context"
	"testing"
)

func TestBug06_CurtailmentReschedulesGateOpening(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	ctx := context.Background()
	wrID := setupScenario(t, svc)
	res, err := svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wrID, RequestedFlow: 30000, Duration: 1000, WantStart: 20000})
	if err != nil {
		t.Fatal(err)
	}
	before := res.Schedules[0].TargetOpening
	if _, err := svc.RunCurtailment(ctx, CurtailInput{AvailableFlow: 10000}); err != nil {
		t.Fatal(err)
	}
	after, err := svc.GateSchedules(ctx, res.Schedules[0].GateID, res.Request.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != 1 {
		t.Fatalf("schedules: %+v", after)
	}
	if after[0].TargetOpening >= before {
		t.Fatalf("gate target stayed at the pre-curtailment opening: before=%d after=%d", before, after[0].TargetOpening)
	}
}
