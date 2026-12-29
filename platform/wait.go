package platform

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

// Backoff gives random waits. Their upper limit doubles after each one, up to Max.
type Backoff struct {
	First time.Duration
	Max   time.Duration

	limit time.Duration
}

// Next gives the next wait. First must be above 0, and Max must not be lower than First.
func (b *Backoff) Next() time.Duration {
	assert.Require(errors.Join(
		assert.Parameter("First", b.First > 0, "set a time above 0"),
		// A higher limit does not fit into a duration when it doubles.
		assert.Parameter("Max", b.First <= b.Max && b.Max <= math.MaxInt64/2, "set a time that is not lower than First"),
	))
	b.limit = min(max(b.First, 2*b.limit), b.Max)
	return rand.N(b.limit + 1) //nolint:gosec // The wait is no secret.
}

// Reset starts again with First.
func (b *Backoff) Reset() { b.limit = 0 }

// Wait returns early with the fault of the context if it ends.
func Wait(ctx context.Context, duration time.Duration) error {
	if err := assert.Parameter("duration", duration >= 0, "set 0 or more"); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(duration):
		return nil
	}
}
