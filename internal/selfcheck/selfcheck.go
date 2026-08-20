// Package selfcheck implements the --smoke-test: it boots a fresh in-process
// service backed by a temporary SQLite file and drives the full scheduling
// scenario, asserting every theme-specific boundary. It exits non-zero on any
// assertion failure. The test does not touch the network or external services.
package selfcheck

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"task134-irrigate/internal/clock"
	"task134-irrigate/internal/model"
	"task134-irrigate/internal/service"
	"task134-irrigate/internal/store"
)

// Run executes the smoke test. Returns nil on success.
func Run() error {
	dir, err := os.MkdirTemp("", "task134-selfcheck-")
	if err != nil {
		return fmt.Errorf("mkdtemp: %w", err)
	}
	defer os.RemoveAll(dir)

	dbPath := filepath.Join(dir, "irrigate.db")
	st, err := store.New(dbPath)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()

	clk := clock.NewFake(0)
	svc := service.New(st, clk)
	ctx := context.Background()

	if _, err := svc.CreateReservoir(ctx, service.ReservoirInput{
		Capacity: 100_000_000, Storage: 80_000_000, MinPool: 1_000_000,
		MaxReleaseRate: 60_000, Inflow: 2000, LossRateBp: 0,
	}); err != nil {
		return fmt.Errorf("create reservoir: %w", err)
	}

	// Canal: RESERVOIR_OUTLET -> N1 -> N2 (turnout reach), with a gate at N1.
	if _, err := svc.AddReach(ctx, service.ReachInput{
		ID: "r1", FromNode: "RESERVOIR_OUTLET", ToNode: "N1",
		Length: 2000, Capacity: 60_000, Velocity: 1000, SeepageBp: 50, EvapBp: 10,
	}); err != nil {
		return fmt.Errorf("add r1: %w", err)
	}
	if _, err := svc.AddReach(ctx, service.ReachInput{
		ID: "r2", FromNode: "N1", ToNode: "N2",
		Length: 3000, Capacity: 60_000, Velocity: 1000, SeepageBp: 40, EvapBp: 5,
	}); err != nil {
		return fmt.Errorf("add r2: %w", err)
	}

	// Cycle rejection: N2 -> RESERVOIR_OUTLET would close a cycle.
	_, cycleErr := svc.AddReach(ctx, service.ReachInput{
		ID: "r3", FromNode: "N2", ToNode: "RESERVOIR_OUTLET",
		Length: 1000, Capacity: 1000, Velocity: 1000, SeepageBp: 0, EvapBp: 0,
	})
	if cycleErr == nil {
		return fmt.Errorf("expected cycle rejection, got nil")
	}

	if _, err := svc.AddGate(ctx, service.GateInput{
		NodeID: "N1", MaxOpening: 100, MinOpening: 0, RampRate: 20, DischargeCoef: 60_000,
	}); err != nil {
		return fmt.Errorf("add gate: %w", err)
	}
	if _, err := svc.AddTurnout(ctx, service.TurnoutInput{ReachID: "r2"}); err != nil {
		return fmt.Errorf("add turnout: %w", err)
	}

	turnouts, err := svc.ListTurnouts(ctx)
	if err != nil {
		return err
	}
	if len(turnouts) != 1 {
		return fmt.Errorf("turnouts: want 1, got %d", len(turnouts))
	}
	wr, err := svc.RegisterWaterRight(ctx, service.WaterRightInput{
		Holder: "FarmA", Priority: 1, SeasonalCap: 30_000_000, TurnoutID: turnouts[0].ID,
	})
	if err != nil {
		return fmt.Errorf("register water right: %w", err)
	}
	wr2, err := svc.RegisterWaterRight(ctx, service.WaterRightInput{
		Holder: "FarmB", Priority: 2, SeasonalCap: 30_000_000, TurnoutID: turnouts[0].ID,
	})
	if err != nil {
		return fmt.Errorf("register water right 2: %w", err)
	}

	// Submit a request; verify propagation delay + loss amplification.
	clk.Set(0)
	if err := svc.SetClock(ctx, 0); err != nil {
		return err
	}
	// travel_time = ceil(2000*1000/1000) + ceil(3000*1000/1000) = 2000 + 3000 = 5000
	res, err := svc.SubmitDeliveryRequest(ctx, service.RequestInput{
		WaterRightID: wr.ID, RequestedFlow: 5000, Duration: 3600, WantStart: 10000,
	})
	if err != nil {
		return fmt.Errorf("submit request: %w", err)
	}
	if res.Request.TravelTime != 5000 {
		return fmt.Errorf("travel time: want 5000, got %d", res.Request.TravelTime)
	}
	if res.Request.ScheduledAt != 5000 { // want_start - travel
		return fmt.Errorf("open_at: want 5000, got %d", res.Request.ScheduledAt)
	}
	if res.Request.ArrivalAt != 10000 {
		return fmt.Errorf("arrival_at: want 10000, got %d", res.Request.ArrivalAt)
	}
	if res.Request.ReleaseFlow <= res.Request.ActualFlow {
		return fmt.Errorf("release must exceed delivery (loss amplification): release=%d flow=%d", res.Request.ReleaseFlow, res.Request.ActualFlow)
	}
	// Per-reach loss uses the downstream-end flow convention (consistent with
	// ReleaseFlow). r1 loss is computed against the flow leaving r1 (= the flow
	// entering r2 = 5068), not against the release (5129).
	if len(res.ReachFlows) != 2 {
		return fmt.Errorf("reach flows: want 2, got %d", len(res.ReachFlows))
	}
	// r2 downstream = 5000, loss = 5000*45*3000/1e7 = 67.5 -> 68.
	if res.ReachFlows[0].ReachID != "r1" {
		return fmt.Errorf("reach order: got %+v", res.ReachFlows[0])
	}
	// r1 downstream = 5068, loss = 5068*60*2000/1e7 = 60.816 -> 61.
	if res.ReachFlows[0].Loss != 61 {
		return fmt.Errorf("r1 loss: want 61, got %d", res.ReachFlows[0].Loss)
	}
	if res.ReachFlows[1].ReachID != "r2" || res.ReachFlows[1].Loss != 68 {
		return fmt.Errorf("r2 loss: want 68, got %v", res.ReachFlows[1])
	}

	// Advance clock: 5000 -> RELEASING, 10000 -> DELIVERING, 13600 -> COMPLETED.
	if _, err := svc.AdvanceClock(ctx, 5000); err != nil { // now=5000
		return fmt.Errorf("advance to 5000: %w", err)
	}
	req, _ := svc.GetDeliveryRequest(ctx, res.Request.ID)
	if req.State != model.StateReleasing {
		return fmt.Errorf("at 5000: want RELEASING, got %s", req.State)
	}
	if _, err := svc.AdvanceClock(ctx, 5000); err != nil { // now=10000
		return fmt.Errorf("advance to 10000: %w", err)
	}
	req, _ = svc.GetDeliveryRequest(ctx, res.Request.ID)
	if req.State != model.StateDelivering {
		return fmt.Errorf("at 10000: want DELIVERING, got %s", req.State)
	}
	if _, err := svc.AdvanceClock(ctx, 3600); err != nil { // now=13600
		return fmt.Errorf("advance to 13600: %w", err)
	}
	req, _ = svc.GetDeliveryRequest(ctx, res.Request.ID)
	if req.State != model.StateCompleted {
		return fmt.Errorf("at 13600: want COMPLETED, got %s", req.State)
	}
	// delivered = 5000 * 3600 = 18_000_000; losses = (release-5000)*3600
	rec, _ := svc.GetDeliveryRecord(ctx, res.Request.ID)
	if rec.Delivered != 18_000_000 {
		return fmt.Errorf("delivered: want 18000000, got %d", rec.Delivered)
	}
	expLosses := (res.Request.ReleaseFlow - 5000) * 3600
	if rec.Losses != expLosses {
		return fmt.Errorf("losses: want %d, got %d", expLosses, rec.Losses)
	}

	// Curtailment: two rights, priority 1 and 2, available < total demand.
	// Use a fresh pair of requests for a clean curtailment demonstration.
	res2, err := svc.SubmitDeliveryRequest(ctx, service.RequestInput{
		WaterRightID: wr.ID, RequestedFlow: 5000, Duration: 100, WantStart: 100000,
	})
	if err != nil {
		return fmt.Errorf("submit request for curtail: %w", err)
	}
	res3, err := svc.SubmitDeliveryRequest(ctx, service.RequestInput{
		WaterRightID: wr2.ID, RequestedFlow: 5000, Duration: 100, WantStart: 100000,
	})
	if err != nil {
		return fmt.Errorf("submit request2 for curtail: %w", err)
	}
	_ = res2
	_ = res3
	cut, err := svc.RunCurtailment(ctx, service.CurtailInput{AvailableFlow: 6000})
	if err != nil {
		return fmt.Errorf("curtailment: %w", err)
	}
	if len(cut.Lines) != 2 {
		return fmt.Errorf("curtail lines: want 2, got %d", len(cut.Lines))
	}
	if cut.Lines[0].WaterRightID != wr.ID || cut.Lines[0].FulfillmentBp != 10000 {
		return fmt.Errorf("senior not fully served: %+v", cut.Lines[0])
	}
	if cut.Lines[1].FulfillmentBp >= 10000 || cut.Lines[1].ActualFlow != 1000 {
		return fmt.Errorf("junior partial wrong: %+v", cut.Lines[1])
	}

	// ReconcileAll idempotent + storage matches snapshot.
	rep1, err := svc.ReconcileAll(ctx)
	if err != nil {
		return fmt.Errorf("reconcile1: %w", err)
	}
	rep2, err := svc.ReconcileAll(ctx)
	if err != nil {
		return fmt.Errorf("reconcile2: %w", err)
	}
	if rep1.ReservoirStorage != rep2.ReservoirStorage {
		return fmt.Errorf("reconcile not idempotent: %d vs %d", rep1.ReservoirStorage, rep2.ReservoirStorage)
	}
	if !rep1.StorageMatch {
		return fmt.Errorf("storage mismatch: recomputed %d vs stored %d", rep1.ReservoirStorage, rep1.StoredStorage)
	}

	// Frontend page is served: assert the embedded index.html is non-empty.
	if err := assertFrontendServed(); err != nil {
		return err
	}

	fmt.Println("selfcheck OK")
	return nil
}
