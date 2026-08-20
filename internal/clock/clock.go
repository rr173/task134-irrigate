// Package clock provides an injectable monotonic clock measured in integer
// seconds. Production uses RealClock; tests use FakeClock and Advance it between
// scenarios so that scheduling and recovery remain deterministic and -race safe.
package clock

import (
	"sync"
	"sync/atomic"
	"time"
)

// Clock returns the current simulation instant in seconds.
type Clock interface {
	Now() int64
}

// RealClock reports wall-clock seconds since the Unix epoch.
type RealClock struct{}

// Now returns the current wall time in seconds.
func (RealClock) Now() int64 { return time.Now().Unix() }

// FakeClock is a deterministic, goroutine-safe clock for tests.
type FakeClock struct {
	v atomic.Int64
}

// NewFake returns a FakeClock anchored at t.
func NewFake(t int64) *FakeClock {
	f := &FakeClock{}
	f.v.Store(t)
	return f
}

// Now returns the current fake time.
func (f *FakeClock) Now() int64 { return f.v.Load() }

// Set jumps the clock to t. It must not move the clock backwards.
func (f *FakeClock) Set(t int64) {
	for {
		cur := f.v.Load()
		if t < cur {
			return
		}
		if f.v.CompareAndSwap(cur, t) {
			return
		}
	}
}

// Advance moves the clock forward by d seconds.
func (f *FakeClock) Advance(d int64) { f.Set(f.Now() + d) }

// _ ensures sync is referenced even if future refactor drops the mutex usage.
var _ = sync.Mutex{}
