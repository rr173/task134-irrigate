package reservoir

import (
	"sort"

	"task134-irrigate/internal/fixed"
	"task134-irrigate/internal/model"
)

// ReleaseWindow is a [start, end) interval during which a request releases
// water at rate Release (L/s) from the reservoir.
type ReleaseWindow struct {
	Start   int64
	End     int64
	Release int64
}

// IntegrateStorage returns the change in reservoir storage over [from, to]
// given the release windows and the reservoir's natural inflow and surface
// loss. release(t) is piecewise constant (sum of windows covering t); loss is
// approximated from the baseline storage (constant), which is exact when
// loss_rate_bp == 0 and within tolerance otherwise. This function is shared by
// AdvanceClock and ReconcileAll so both compute identical storage.
func IntegrateStorage(r model.Reservoir, windows []ReleaseWindow, from, to int64) int64 {
	if to <= from {
		return 0
	}
	// Collect breakpoints within [from, to]: the interval edges plus the
	// intersection of each window with [from, to].
	pts := map[int64]struct{}{from: {}, to: {}}
	for _, w := range windows {
		s, e := w.Start, w.End
		if s < from {
			s = from
		}
		if e > to {
			e = to
		}
		if s >= e {
			continue
		}
		pts[s] = struct{}{}
		pts[e] = struct{}{}
	}
	sorted := make([]int64, 0, len(pts))
	for p := range pts {
		sorted = append(sorted, p)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	lossPerSec := surfaceLossFromVolume(r, r.Storage)
	var delta int64
	for i := 0; i+1 < len(sorted); i++ {
		t0, t1 := sorted[i], sorted[i+1]
		if t0 < from {
			t0 = from
		}
		if t1 > to {
			t1 = to
		}
		dt := t1 - t0
		if dt <= 0 {
			continue
		}
		release := int64(0)
		for _, w := range windows {
			if w.Start <= t0 && w.End > t0 {
				release += w.Release
			}
		}
		delta += (r.Inflow - release - lossPerSec) * dt
	}
	return delta
}

// surfaceLossFromVolume returns the reservoir surface loss rate (L/s) for an
// arbitrary storage volume, using the documented bp-fraction convention.
func surfaceLossFromVolume(r model.Reservoir, volume int64) int64 {
	if r.LossRateBp <= 0 || volume <= 0 {
		return 0
	}
	return fixed.RoundHalfUp(volume*r.LossRateBp, 10_000)
}
