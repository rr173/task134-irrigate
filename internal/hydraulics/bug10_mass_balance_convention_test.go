package hydraulics

import (
	"testing"

	"task134-irrigate/internal/model"
)

func TestBug10_MassBalanceMatchesProfileLossConvention(t *testing.T) {
	r := model.Reach{ID: "r", Length: 1000, SeepageBp: 10000}
	profile := Profile([]model.Reach{r}, 1000)
	if len(profile) != 1 {
		t.Fatal("missing profile")
	}
	got := ReachMassBalance(r, profile[0].Upstream, profile[0].Downstream)
	if !got.Pass || got.Delta != 0 {
		t.Fatalf("profile is physically balanced but quality check failed: %+v", got)
	}
}
