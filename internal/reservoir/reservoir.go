// Package reservoir models the storage/release accounting and the bounds that
// the scheduling engine enforces: release must not exceed the max release rate,
// and storage must not fall below the minimum pool.
package reservoir

import (
	"task134-irrigate/internal/fixed"
	"task134-irrigate/internal/model"
)

// CanRelease reports whether r may release flow immediately.
func CanRelease(r model.Reservoir, flow int64) bool {
	return flow <= r.MaxReleaseRate
}

// StepStorage returns the storage after dt seconds given inflow and release.
// storage += (inflow - release - loss) * dt. It does NOT enforce bounds; the
// caller validates with WithinBounds.
func StepStorage(r model.Reservoir, dt int64) int64 {
	lossPerSec := fixed.RoundHalfUp(r.Storage*r.LossRateBp, 10_000_000) // crude surface loss
	delta := (r.Inflow - r.CurrentRelease - lossPerSec) * dt
	return r.Storage + delta
}

// WithinBounds reports whether storage stays at or above min pool and at or
// below capacity.
func WithinBounds(r model.Reservoir, storage int64) bool {
	return storage >= r.MinPool && storage <= r.Capacity
}

// SurfaceLossPerSecond returns the reservoir's surface loss rate (L/s) derived
// from the current storage and loss-rate basis points. 1 bp = 1e-4 fraction.
func SurfaceLossPerSecond(r model.Reservoir) int64 {
	return fixed.RoundHalfUp(r.Storage*r.LossRateBp, 10_000_000)
}
