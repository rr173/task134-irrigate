package service

import (
	"context"
	"sort"
	"testing"
)

func TestBug03_CurtailmentUpdatesEveryRequestForOneRight(t *testing.T) {
	svc, cleanup := newSvc(t)
	defer cleanup()
	ctx := context.Background()
	wrID := setupScenario(t, svc)
	first, err := svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wrID, RequestedFlow: 5000, Duration: 100, WantStart: 100000})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.SubmitDeliveryRequest(ctx, RequestInput{WaterRightID: wrID, RequestedFlow: 5000, Duration: 100, WantStart: 100000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunCurtailment(ctx, CurtailInput{AvailableFlow: 6000}); err != nil {
		t.Fatal(err)
	}
	requests := []string{first.Request.ID, second.Request.ID}
	sort.Strings(requests)
	got := make(map[string]int64, 2)
	for _, id := range requests {
		req, err := svc.GetDeliveryRequest(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		got[id] = req.ActualFlow
	}
	if got[requests[0]] != 5000 || got[requests[1]] != 1000 {
		t.Fatalf("same-right requests were not allocated in stable order: %v", got)
	}
}
