package wait

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

// limits are the ones of the waits at one place. The longest wait is above the first value, and at most the second one.
type limits struct{ above, atMost time.Duration }

func (want limits) check(t *testing.T, number int, waits []time.Duration) {
	t.Helper()
	shortest, longest := slices.Min(waits), slices.Max(waits)
	if shortest < 0 || shortest >= time.Second || longest <= want.above || longest > want.atMost {
		t.Errorf("wait %d is from %v to %v, want from 0 to between %v and %v", number, shortest, longest, want.above, want.atMost)
	}
}

func TestBackoffGrowsToItsLimit(t *testing.T) {
	t.Parallel()
	backoff := Backoff{First: time.Second, Max: 5 * time.Second}
	// The waits are random. In 200 rounds, the longest one at each place is in practice always above the first value.
	want := []limits{
		{0, time.Second},
		{time.Second, 2 * time.Second},
		{2 * time.Second, 4 * time.Second},
		{4 * time.Second, 5 * time.Second},
		{4 * time.Second, 5 * time.Second},
	}
	waits := make([][]time.Duration, len(want))
	for range 200 {
		for place := range want {
			waits[place] = append(waits[place], backoff.Next())
		}
		backoff.Reset()
	}
	for place, limit := range want {
		limit.check(t, place+1, waits[place])
	}
}

func TestTheLimitsOfBackoffArePermitted(t *testing.T) {
	t.Parallel()
	for _, backoff := range []Backoff{{First: time.Second, Max: time.Second}, {First: time.Second, Max: math.MaxInt64 / 2}} {
		if wait := backoff.Next(); wait < 0 || wait > time.Second {
			t.Errorf("%+v gives %v", backoff, wait)
		}
	}
}

func TestForEndsWithTheContext(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := For(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("For = %v", err)
	}
	for _, duration := range []time.Duration{0, time.Millisecond} {
		if err := For(t.Context(), duration); err != nil {
			t.Errorf("For(%v) = %v", duration, err)
		}
	}
}
