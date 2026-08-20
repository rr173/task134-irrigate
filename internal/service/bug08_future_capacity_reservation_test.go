package service

import (
	"context"
	"errors"
	"testing"

	"task134-irrigate/internal/model"
)

func TestBug08_SubmissionReservesFutureReachCapacity(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	ctx := context.Background()
	if _, err := svc.CreateReservoir(ctx, ReservoirInput{Capacity: 1_000_000, Storage: 900_000, MinPool: 1, MaxReleaseRate: 100_000}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddReach(ctx, ReachInput{ID: "r", FromNode: "RESERVOIR_OUTLET", ToNode: "n", Length: 1, Capacity: 50_000, Velocity: 1000}); err != nil {
		t.Fatal(err)
	}
	tnt, err := svc.AddTurnout(ctx, TurnoutInput{ReachID: "r"})
	if err != nil {
		t.Fatal(err)
	}
	wr1, err := svc.RegisterWaterRight(ctx, WaterRightInput{Holder: "A", Priority: 1, SeasonalCap: 10_000_000, TurnoutID: tnt.ID})
	if err != nil {
		t.Fatal(err)
	}
	wr2, err := svc.RegisterWaterRight(ctx, WaterRightInput{Holder: "B", Priority: 2, SeasonalCap: 10_000_000, TurnoutID: tnt.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wr1.ID, RequestedFlow: 30000, Duration: 100, WantStart: 2000}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wr2.ID, RequestedFlow: 30000, Duration: 100, WantStart: 2000}); err == nil || !errors.Is(err, model.ErrCapacity) {
		t.Fatalf("future overlapping reservation should exceed reach capacity, got %v", err)
	}
}
