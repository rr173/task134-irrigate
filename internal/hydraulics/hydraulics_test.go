package hydraulics

import (
	"testing"

	"task134-irrigate/internal/model"
)

func r(id string, length, capacity, velocity, seep, evap int64) model.Reach {
	return model.Reach{ID: id, FromNode: "a", ToNode: "b", Length: length, Capacity: capacity, Velocity: velocity, SeepageBp: seep, EvapBp: evap}
}

func TestTravelTime_CeilPerReach(t *testing.T) {
	path := []model.Reach{
		r("r1", 2000, 1000, 1000, 0, 0),
		r("r2", 3000, 1000, 1000, 0, 0),
	}
	// 2000*1000/1000 = 2000; 3000*1000/1000 = 3000; sum = 5000.
	if got := TravelTime(path); got != 5000 {
		t.Fatalf("travel time: want 5000, got %d", got)
	}
}

func TestTravelTime_CeilingFractional(t *testing.T) {
	path := []model.Reach{r("r1", 1000, 1000, 300, 0, 0)}
	// 1000*1000/300 = 3333.33 -> ceil = 3334
	if got := TravelTime(path); got != 3334 {
		t.Fatalf("travel time ceil: want 3334, got %d", got)
	}
}

func TestLossPerSecond(t *testing.T) {
	rc := r("r1", 2000, 1000, 1000, 50, 10)
	// loss = 1000 * (50+10) * 2000 / 1e7 = 1000*60*2000/1e7 = 12
	if got := LossPerSecond(1000, rc); got != 12 {
		t.Fatalf("loss: want 12, got %d", got)
	}
}

func TestReleaseFlow_LossAmplification(t *testing.T) {
	path := []model.Reach{
		r("r1", 2000, 100000, 1000, 50, 10), // 60 bp/km over 2km
		r("r2", 3000, 100000, 1000, 40, 5),  // 45 bp/km over 3km
	}
	delivery := int64(5000)
	// r2 loss = 5000*45*3000/1e7 = 67.5 -> round half up = 68
	// r2 upstream flow = 5068
	// r1 loss = 5068*60*2000/1e7 = 60.816 -> 61
	// release = 5068 + 61 = 5129
	got := ReleaseFlow(path, delivery)
	if got <= delivery {
		t.Fatalf("release must exceed delivery: got %d <= %d", got, delivery)
	}
	// Recompute precisely.
	flow := delivery
	flow += LossPerSecond(flow, path[1]) // 5068
	flow += LossPerSecond(flow, path[0]) // 5068 + 61 = 5129
	if got != flow {
		t.Fatalf("release: want %d, got %d", flow, got)
	}
}

func TestFlowEntering_DecreasesDownstream(t *testing.T) {
	path := []model.Reach{
		r("r1", 1000, 100000, 1000, 100, 0), // 100 bp/km * 1km = 1% loss
		r("r2", 1000, 100000, 1000, 100, 0),
	}
	flows := FlowEntering(path, 10000)
	// upstream of r1 = release = 10000 + loss(r2) + loss(r1 chain)
	// loss(r2) over flow entering r2; compute iteratively as ReleaseFlow does.
	if flows[0] <= flows[1] {
		t.Fatalf("upstream flow must exceed downstream: %v", flows)
	}
}

func TestReachMassBalance(t *testing.T) {
	rc := r("r1", 2000, 1000, 1000, 50, 10)
	inflow := int64(1000)
	loss := LossPerSecond(inflow, rc) // 12
	qr := ReachMassBalance(rc, inflow, inflow-loss)
	if !qr.Pass {
		t.Fatalf("expected pass, got %+v", qr)
	}
	// Tampered outflow breaks it.
	qr2 := ReachMassBalance(rc, inflow, inflow-loss+5)
	if qr2.Pass {
		t.Fatalf("expected fail for tampered outflow, got %+v", qr2)
	}
}
