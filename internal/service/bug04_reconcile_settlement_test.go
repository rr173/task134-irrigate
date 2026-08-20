package service

import (
	"context"
	"testing"
)

func TestBug04_ReconcileSettlesRequestThatExpiredDuringRestart(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	ctx := context.Background()
	wrID := setupScenario(t, svc)
	res, err := svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wrID, RequestedFlow: 5000, Duration: 100, WantStart: 10000})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetClock(ctx, res.Request.ArrivalAt+res.Request.Duration+1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReconcileAll(ctx); err != nil {
		t.Fatal(err)
	}
	rec, err := svc.GetDeliveryRecord(ctx, res.Request.ID)
	if err != nil {
		t.Fatalf("expired request has no delivery record after reconcile: %v", err)
	}
	if rec.Delivered != res.Request.ActualFlow*res.Request.Duration {
		t.Fatalf("record delivered=%d, want %d", rec.Delivered, res.Request.ActualFlow*res.Request.Duration)
	}
	right, err := svc.GetWaterRight(ctx, wrID)
	if err != nil {
		t.Fatal(err)
	}
	if right.Used != rec.Delivered {
		t.Fatalf("water-right usage=%d, want %d", right.Used, rec.Delivered)
	}
}
