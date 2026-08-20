package service

import (
	"context"
	"testing"

	"task134-irrigate/internal/gate"
)

func TestBug02_GateReportShowsOpeningDuringRamp(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	ctx := context.Background()
	wrID := setupScenario(t, svc)
	res, err := svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wrID, RequestedFlow: 30000, Duration: 1000, WantStart: 20000})
	if err != nil {
		t.Fatal(err)
	}
	gates, err := svc.ListGates(ctx)
	if err != nil || len(gates) != 1 {
		t.Fatalf("gates: %v %d", err, len(gates))
	}
	lead := gate.LeadTime(gates[0], res.Schedules[0].TargetOpening)
	if lead <= 2 {
		t.Fatalf("scenario did not create a multi-step ramp: lead=%d target=%d", lead, res.Schedules[0].TargetOpening)
	}
	rampAt := res.Schedules[0].OpenAt - lead + 2
	if err := svc.SetClock(ctx, rampAt); err != nil {
		t.Fatal(err)
	}
	reports, err := svc.GateSchedules(ctx, gates[0].ID, "")
	if err != nil {
		t.Fatal(err)
	}
	want := int64(2) * gates[0].RampRate
	if want > res.Schedules[0].TargetOpening {
		want = res.Schedules[0].TargetOpening
	}
	if len(reports) != 1 || reports[0].Opening != want {
		t.Fatalf("ramping gate opening: want %d, got %+v", want, reports)
	}
}
