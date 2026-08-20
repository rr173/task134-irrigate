package store

import (
	"context"
	"path/filepath"
	"testing"

	"task134-irrigate/internal/model"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	st, err := New(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestReservoirCRUD(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	r := model.Reservoir{ID: "res1", Capacity: 1000, Storage: 800, MinPool: 100, MaxReleaseRate: 50, Inflow: 5, LossRateBp: 0, InitialStorage: 800}
	if err := st.UpsertReservoir(ctx, r); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetReservoir(ctx, "res1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Capacity != 1000 || got.Storage != 800 {
		t.Fatalf("got %+v", got)
	}
	if _, err := st.GetReservoir(ctx, "missing"); err != model.ErrNotFound {
		t.Fatalf("missing: want ErrNotFound, got %v", err)
	}
}

func TestRequestPathRoundtrip(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	req := model.DeliveryRequest{
		ID: "req1", WaterRightID: "wr1", RequestedFlow: 100, Duration: 10, WantStart: 50,
		State: model.StateScheduled, ActualFlow: 100, FulfillmentBp: 10000,
		ReleaseFlow: 110, ArrivalAt: 60, ScheduledAt: 40, RampStart: 35, TravelTime: 10,
		PathReaches: "r1,r2",
	}
	if err := st.InsertDeliveryRequest(ctx, req); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetDeliveryRequest(ctx, "req1")
	if err != nil {
		t.Fatal(err)
	}
	if got.PathReaches != "r1,r2" || got.State != model.StateScheduled {
		t.Fatalf("roundtrip: %+v", got)
	}
	ids := PathReachIDs(got.PathReaches)
	if len(ids) != 2 || ids[0] != "r1" || ids[1] != "r2" {
		t.Fatalf("path ids: %+v", ids)
	}
}

func TestWithTx_Rollback(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	r := model.Reservoir{ID: "res1", Capacity: 1000, Storage: 800, MinPool: 100, MaxReleaseRate: 50, InitialStorage: 800}
	_ = st.UpsertReservoir(ctx, r)
	err := st.WithTx(ctx, func(tx *Store) error {
		if err := tx.SetReservoirStorage(ctx, "res1", 900, 10); err != nil {
			return err
		}
		// force rollback
		return model.ErrInvariant
	})
	if err == nil {
		t.Fatal("expected rollback error")
	}
	got, _ := st.GetReservoir(ctx, "res1")
	if got.Storage != 800 {
		t.Fatalf("rollback failed: storage=%d", got.Storage)
	}
}

func TestClockState(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	got, err := st.GetClock(ctx)
	if err != nil || got != 0 {
		t.Fatalf("initial clock: got %d err %v", got, err)
	}
	if err := st.SetClock(ctx, 12345); err != nil {
		t.Fatal(err)
	}
	got, _ = st.GetClock(ctx)
	if got != 12345 {
		t.Fatalf("clock: want 12345, got %d", got)
	}
}

func TestEventsAppend(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	_ = st.AppendEvent(ctx, model.Event{Type: "x", Payload: "{}", At: 1})
	_ = st.AppendEvent(ctx, model.Event{Type: "y", Payload: "{}", At: 2})
	evs, err := st.ListEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 || evs[0].Type != "x" || evs[1].Type != "y" {
		t.Fatalf("events: %+v", evs)
	}
}
