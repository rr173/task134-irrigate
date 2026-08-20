package service

import (
	"context"
	"testing"

	"task134-irrigate/internal/model"
)

func TestBug01_GateClosesAfterTargetRamp(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	ctx := context.Background()
	wrID := setupScenario(t, svc)
	res, err := svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wrID, RequestedFlow: 5000, Duration: 100, WantStart: 10000})
	if err != nil {
		t.Fatal(err)
	}
	gates, err := svc.ListGates(ctx)
	if err != nil || len(gates) != 1 {
		t.Fatalf("gates: %v %d", err, len(gates))
	}
	if err := svc.SetClock(ctx, res.Request.ScheduledAt+res.Request.Duration+2); err != nil {
		t.Fatal(err)
	}
	reports, err := svc.GateSchedules(ctx, gates[0].ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || reports[0].State != string(model.GateClosed) {
		t.Fatalf("gate should be closed after its target ramp-down: %+v", reports)
	}
}
