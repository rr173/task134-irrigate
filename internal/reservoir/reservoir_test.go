package reservoir

import (
	"testing"

	"task134-irrigate/internal/model"
)

func TestIntegrateStorage_NoRelease(t *testing.T) {
	r := model.Reservoir{ID: "r", Storage: 80000000, InitialStorage: 80000000, Inflow: 2000, LossRateBp: 0}
	// 2000 L/s inflow over 3600s with no release -> +7,200,000
	windows := []ReleaseWindow{}
	got := IntegrateStorage(r, windows, 0, 3600)
	if got != 2000*3600 {
		t.Fatalf("no release delta: want %d, got %d", 2000*3600, got)
	}
}

func TestIntegrateStorage_ReleaseWindow(t *testing.T) {
	r := model.Reservoir{ID: "r", Storage: 80000000, InitialStorage: 80000000, Inflow: 0, LossRateBp: 0}
	// Release 5000 L/s over [100, 200]: -5000*100 = -500000
	windows := []ReleaseWindow{{Start: 100, End: 200, Release: 5000}}
	got := IntegrateStorage(r, windows, 0, 300)
	if got != -500000 {
		t.Fatalf("release delta: want -500000, got %d", got)
	}
}

func TestIntegrateStorage_Piecewise(t *testing.T) {
	r := model.Reservoir{ID: "r", Storage: 0, InitialStorage: 0, Inflow: 1000, LossRateBp: 0}
	// inflow 1000 over [0,1000] = +1,000,000; release 3000 over [200,400] = -600,000
	windows := []ReleaseWindow{{Start: 200, End: 400, Release: 3000}}
	got := IntegrateStorage(r, windows, 0, 1000)
	want := int64(1000*1000 - 3000*200)
	if got != want {
		t.Fatalf("piecewise: want %d, got %d", want, got)
	}
}

func TestWithinBounds(t *testing.T) {
	r := model.Reservoir{Capacity: 1000, MinPool: 100}
	if !WithinBounds(r, 500) {
		t.Fatalf("500 in [100,1000]")
	}
	if WithinBounds(r, 99) {
		t.Fatalf("99 below min pool")
	}
	if WithinBounds(r, 1001) {
		t.Fatalf("1001 above capacity")
	}
}
