// Package fixed provides integer fixed-point rounding helpers used across the
// irrigation scheduling engine. All water-volume and hydraulic computations are
// expressed in integer units (liters, liters/second, meters, millimeters/second,
// basis points per kilometer) and must avoid floating point so that restart
// recovery replays bit-identical results.
package fixed

// RoundHalfUp returns round(n/d) with half-up tie-breaking for non-negative n.
// It is the canonical rounding used for conveyance-loss and volume accounting.
func RoundHalfUp(n, d int64) int64 {
	if d <= 0 {
		return 0
	}
	if n < 0 {
		// Mirror the positive behavior so signed arithmetic stays consistent.
		q := -n / d
		r := -n % d
		if r*2 >= d {
			q++
		}
		return -q
	}
	q := n / d
	r := n % d
	if r*2 >= d {
		q++
	}
	return q
}

// CeilDiv returns ceil(n/d) for positive d. Used for travel-time computation
// where water must not be assumed to arrive earlier than the slowest reach.
func CeilDiv(n, d int64) int64 {
	if d <= 0 {
		return 0
	}
	if n < 0 {
		// Negative numerators are unexpected in this engine; fall back to 0.
		return 0
	}
	q := n / d
	if n%d != 0 {
		q++
	}
	return q
}

// Min returns the smaller of two int64 values.
func Min(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// Max returns the larger of two int64 values.
func Max(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// Clamp restricts v to the inclusive range [lo, hi].
func Clamp(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// MulBP returns v scaled by basis points bp (1 bp = 1/100 of a percent),
// i.e. v * bp / 10_000, rounded half-up. Used for percentage-derived quantities.
func MulBP(v, bp int64) int64 {
	return RoundHalfUp(v*bp, 10_000)
}
