package wait

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

func TestBackoffGrowsToItsLimit(t *testing.T) {
	t.Parallel()
	backoff := Backoff{First: time.Second, Max: 5 * time.Second}
	// The waits are random. In 200 rounds, the longest one at each place is in practice always above the first value.
	want := []struct{ above, atMost time.Duration }{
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
		shortest, longest := slices.Min(waits[place]), slices.Max(waits[place])
		if shortest < 0 || shortest >= time.Second || longest <= limit.above || longest > limit.atMost {
			t.Errorf("wait %d is from %v to %v, want from 0 to between %v and %v", place+1, shortest, longest, limit.above, limit.atMost)
		}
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
