package ista

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"
)

// Clock is the source of time and sleeping, injectable so tests do not have to wait.
type Clock interface {
	// Sleep waits for d or until ctx is done, in which case it returns the context error.
	Sleep(ctx context.Context, d time.Duration) error
	// Now returns the current time, used to resolve Retry-After dates and LastRequestAt.
	Now() time.Time
}

// SystemClock is the Clock backed by the time package.
type SystemClock struct{}

// Sleep waits for d or until ctx is done.
func (SystemClock) Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}

	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("sleeping: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

// Now returns the current time.
func (SystemClock) Now() time.Time {
	return time.Now()
}

// Rand is the source of randomness for backoff and request jitter, injectable so tests are
// deterministic. *rand.Rand of math/rand/v2 implements it.
type Rand interface {
	// Int64N returns a number in [0, n).
	Int64N(n int64) int64
}

type systemRand struct{}

func (systemRand) Int64N(n int64) int64 {
	return rand.Int64N(n) //nolint:gosec // jitter for request pacing, not security sensitive
}

func randomInt(source Rand, low, high int64) int64 {
	if high <= low {
		return low
	}

	return low + source.Int64N(high-low+1)
}
