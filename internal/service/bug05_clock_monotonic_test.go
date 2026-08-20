package service

import (
	"context"
	"testing"
)

func TestBug05_SetClockCannotPersistBackwardTime(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	ctx := context.Background()
	if err := svc.SetClock(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetClock(ctx, 90); err != nil {
		return
	}
	got, err := svc.Clock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != 100 {
		t.Fatalf("clock moved backward in persistence: got %d, want 100", got)
	}
}
