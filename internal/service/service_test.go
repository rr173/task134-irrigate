package service

import (
	"context"
	"path/filepath"
	"testing"

	"task134-irrigate/internal/clock"
	"task134-irrigate/internal/model"
	"task134-irrigate/internal/store"
)

func newSvc(t *testing.T) (*Service, func()) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.New(filepath.Join(dir, "svc.db"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	clk := clock.NewFake(0)
	svc := New(st, clk)
	return svc, func() { st.Close() }
}

func setupScenario(t *testing.T, svc *Service) string {
	t.Helper()
	ctx := context.Background()
	res, err := svc.CreateReservoir(ctx, ReservoirInput{
		Capacity: 100_000_000, Storage: 80_000_000, MinPool: 1_000_000,
		MaxReleaseRate: 60_000, Inflow: 2000, LossRateBp: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddReach(ctx, ReachInput{
		ID: "r1", FromNode: "RESERVOIR_OUTLET", ToNode: "n1",
		Length: 2000, Capacity: 60_000, Velocity: 1000, SeepageBp: 50, EvapBp: 10,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddReach(ctx, ReachInput{
		ID: "r2", FromNode: "n1", ToNode: "n2",
		Length: 3000, Capacity: 60_000, Velocity: 1000, SeepageBp: 40, EvapBp: 5,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddGate(ctx, GateInput{
		NodeID: "n1", MaxOpening: 100, MinOpening: 0, RampRate: 20, DischargeCoef: 60_000,
	}); err != nil {
		t.Fatal(err)
	}
	turnouts, err := svc.ListTurnouts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(turnouts) != 0 {
		// We add a turnout next.
	}
	tnt, err := svc.AddTurnout(ctx, TurnoutInput{ReachID: "r2"})
	if err != nil {
		t.Fatal(err)
	}
	wr, err := svc.RegisterWaterRight(ctx, WaterRightInput{
		Holder: "FarmA", Priority: 1, SeasonalCap: 50_000_000, TurnoutID: tnt.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = res
	return wr.ID
}

func TestSubmitRequest_PropagationAndLoss(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	wrID := setupScenario(t, svc)
	ctx := context.Background()
	_ = svc.SetClock(ctx, 0)
	res, err := svc.SubmitDeliveryRequest(ctx, RequestInput{
		WaterRightID: wrID, RequestedFlow: 5000, Duration: 3600, WantStart: 10000,
	})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if res.Request.TravelTime != 5000 {
		t.Fatalf("travel: want 5000, got %d", res.Request.TravelTime)
	}
	if res.Request.ScheduledAt != 5000 || res.Request.ArrivalAt != 10000 {
		t.Fatalf("schedule: %+v", res.Request)
	}
	if res.Request.ReleaseFlow <= res.Request.ActualFlow {
		t.Fatalf("loss amplification missing: release=%d flow=%d", res.Request.ReleaseFlow, res.Request.ActualFlow)
	}
}

func TestLifecycle_ClockAdvances(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	wrID := setupScenario(t, svc)
	ctx := context.Background()
	_ = svc.SetClock(ctx, 0)
	res, err := svc.SubmitDeliveryRequest(ctx, RequestInput{
		WaterRightID: wrID, RequestedFlow: 5000, Duration: 3600, WantStart: 10000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AdvanceClock(ctx, 5000); err != nil {
		t.Fatal(err)
	}
	req, _ := svc.GetDeliveryRequest(ctx, res.Request.ID)
	if req.State != model.StateReleasing {
		t.Fatalf("at 5000: want RELEASING, got %s", req.State)
	}
	if _, err := svc.AdvanceClock(ctx, 5000); err != nil {
		t.Fatal(err)
	}
	req, _ = svc.GetDeliveryRequest(ctx, res.Request.ID)
	if req.State != model.StateDelivering {
		t.Fatalf("at 10000: want DELIVERING, got %s", req.State)
	}
	if _, err := svc.AdvanceClock(ctx, 3600); err != nil {
		t.Fatal(err)
	}
	req, _ = svc.GetDeliveryRequest(ctx, res.Request.ID)
	if req.State != model.StateCompleted {
		t.Fatalf("at 13600: want COMPLETED, got %s", req.State)
	}
	rec, _ := svc.GetDeliveryRecord(ctx, res.Request.ID)
	if rec.Delivered != 18_000_000 {
		t.Fatalf("delivered: want 18000000, got %d", rec.Delivered)
	}
}

func TestReconcile_IdempotentAndStorageMatches(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	wrID := setupScenario(t, svc)
	ctx := context.Background()
	_ = svc.SetClock(ctx, 0)
	_, err := svc.SubmitDeliveryRequest(ctx, RequestInput{
		WaterRightID: wrID, RequestedFlow: 5000, Duration: 3600, WantStart: 10000,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = svc.AdvanceClock(ctx, 7000) // now=7000, releasing
	rep1, err := svc.ReconcileAll(ctx)
	if err != nil {
		t.Fatalf("reconcile1: %v", err)
	}
	rep2, err := svc.ReconcileAll(ctx)
	if err != nil {
		t.Fatalf("reconcile2: %v", err)
	}
	if rep1.ReservoirStorage != rep2.ReservoirStorage {
		t.Fatalf("not idempotent: %d vs %d", rep1.ReservoirStorage, rep2.ReservoirStorage)
	}
	if !rep1.StorageMatch {
		t.Fatalf("storage mismatch: recompute %d vs stored %d", rep1.ReservoirStorage, rep1.StoredStorage)
	}
}

func TestCurtailment_PriorityOrder(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	wrID := setupScenario(t, svc)
	ctx := context.Background()
	tnt, _ := svc.ListTurnouts(ctx)
	wr2, err := svc.RegisterWaterRight(ctx, WaterRightInput{
		Holder: "FarmB", Priority: 2, SeasonalCap: 50_000_000, TurnoutID: tnt[0].ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.SetClock(ctx, 0)
	_, _ = svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wrID, RequestedFlow: 5000, Duration: 100, WantStart: 100000})
	_, _ = svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wr2.ID, RequestedFlow: 5000, Duration: 100, WantStart: 100000})
	cut, err := svc.RunCurtailment(ctx, CurtailInput{AvailableFlow: 6000})
	if err != nil {
		t.Fatal(err)
	}
	if len(cut.Lines) != 2 {
		t.Fatalf("lines: %d", len(cut.Lines))
	}
	if cut.Lines[0].WaterRightID != wrID || cut.Lines[0].ActualFlow != 5000 {
		t.Fatalf("senior: %+v", cut.Lines[0])
	}
	if cut.Lines[1].ActualFlow != 1000 {
		t.Fatalf("junior: %+v", cut.Lines[1])
	}
}

func TestCycleRejection(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	wrID := setupScenario(t, svc)
	_ = wrID
	ctx := context.Background()
	_, err := svc.AddReach(ctx, ReachInput{
		ID: "r3", FromNode: "n2", ToNode: "RESERVOIR_OUTLET",
		Length: 1000, Capacity: 1000, Velocity: 1000,
	})
	if err == nil {
		t.Fatalf("expected cycle rejection")
	}
}
