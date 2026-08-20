package canalnet

import (
	"testing"

	"task134-irrigate/internal/model"
)

func mkReach(id, from, to string) model.Reach {
	return model.Reach{ID: id, FromNode: from, ToNode: to, Length: 1000, Capacity: 1000, Velocity: 1000}
}

func TestBuild_NoCycle(t *testing.T) {
	reaches := []model.Reach{
		mkReach("r1", "RESERVOIR_OUTLET", "n1"),
		mkReach("r2", "n1", "n2"),
		mkReach("r3", "n2", "n3"),
	}
	net, err := Build(reaches)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	path, err := net.FindPath("RESERVOIR_OUTLET", "r3")
	if err != nil {
		t.Fatalf("find path: %v", err)
	}
	if len(path) != 3 || path[0].ID != "r1" || path[2].ID != "r3" {
		t.Fatalf("unexpected path: %+v", path)
	}
}

func TestBuild_CycleRejected(t *testing.T) {
	reaches := []model.Reach{
		mkReach("r1", "RESERVOIR_OUTLET", "n1"),
		mkReach("r2", "n1", "n2"),
		mkReach("r3", "n2", "n1"), // back edge -> cycle
	}
	if _, err := Build(reaches); err == nil {
		t.Fatalf("expected cycle error")
	}
}

func TestFindPath_NoPath(t *testing.T) {
	reaches := []model.Reach{
		mkReach("r1", "RESERVOIR_OUTLET", "n1"),
		mkReach("r2", "n2", "n3"), // disconnected from reservoir
	}
	net, err := Build(reaches)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if _, err := net.FindPath("RESERVOIR_OUTLET", "r2"); err == nil {
		t.Fatalf("expected no-path error")
	}
}

func TestFindPath_Diamond(t *testing.T) {
	// Diamond: outlet -> n1 -> (n2 | n3) -> n4, turnout on r5 (n4->...).
	reaches := []model.Reach{
		mkReach("r1", "RESERVOIR_OUTLET", "n1"),
		mkReach("r2", "n1", "n2"),
		mkReach("r3", "n1", "n3"),
		mkReach("r4", "n2", "n4"),
		mkReach("r5", "n3", "n4"),
		mkReach("r6", "n4", "n5"),
	}
	net, err := Build(reaches)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	path, err := net.FindPath("RESERVOIR_OUTLET", "r6")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(path) < 3 || path[0].ID != "r1" || path[len(path)-1].ID != "r6" {
		t.Fatalf("unexpected path: %+v", path)
	}
}
