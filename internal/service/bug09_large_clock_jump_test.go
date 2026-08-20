package service

import (
	"context"
	"testing"

	"task134-irrigate/internal/model"
)

func TestBug09_LargeClockAdvanceCompletesRequest(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	ctx := context.Background()
	wrID := setupScenario(t, svc)
	res, err := svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wrID, RequestedFlow: 5000, Duration: 100, WantStart: 10000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdvanceClock(ctx, res.Request.ArrivalAt+res.Request.Duration+1); err != nil {
		t.Fatal(err)
	}
	req, err := svc.GetDeliveryRequest(ctx, res.Request.ID)
	if err != nil {
		t.Fatal(err)
	}
	if req.State != model.StateCompleted {
		t.Fatalf("large clock jump left request in %s", req.State)
	}
}
