package wait_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/expect"
	"github.com/Scrollout/scrollout-f2-shared/wait"
)

var errAway = errors.New("away")

func TestUntilRepeatsAStepThatFails(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	for _, good := range []int{1, 4} {
		tries := 0
		expect.NoError(t, wait.Until(ctx, wait.Backoff{First: time.Millisecond, Max: time.Millisecond}, func(context.Context) error {
			tries++
			if tries < good {
				return errAway
			}
			return nil
		}))
		expect.Equal(t, "tries", tries, good)
	}
}

func TestUntilGivesTheLastFaultAtItsLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer stop()
		var faults []error
		err := wait.Until(ctx, wait.Backoff{First: time.Millisecond, Max: time.Second}, func(context.Context) error {
			faults = append(faults, fmt.Errorf("fault %d", len(faults)+1))
			return faults[len(faults)-1]
		})
		// The first five waits take 31 ms at most.
		if len(faults) < 6 || !errors.Is(err, faults[len(faults)-1]) || errors.Is(err, faults[0]) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Until = %v after %d tries", err, len(faults))
		}
	})
}

func TestWrongParametersAreRefused(t *testing.T) {
	t.Parallel()
	next := func(first, limit time.Duration) func() error {
		return func() error { backoff := wait.Backoff{First: first, Max: limit}; _ = backoff.Next(); return nil }
	}
	limited, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	backoff := wait.Backoff{First: time.Millisecond, Max: time.Millisecond}
	expect.RefuseAll(t, []expect.WrongCall{
		{Function: "Backoff.Next", Parameter: "First", Call: next(0, time.Second)},
		{Function: "Backoff.Next", Parameter: "First", Call: next(-1, time.Second)},
		{Function: "Backoff.Next", Parameter: "Max", Call: next(time.Second, 0)},
		{Function: "Backoff.Next", Parameter: "Max", Call: next(time.Second, time.Millisecond)},
		{Function: "Backoff.Next", Parameter: "Max", Call: next(time.Second, math.MaxInt64)},
		{Function: "For", Parameter: "duration", Call: func() error { return wait.For(t.Context(), -1) }},
		// Without a time limit, the step could repeat for ever.
		{Function: "Until", Parameter: "ctx", Call: func() error { return wait.Until(t.Context(), backoff, func(context.Context) error { return nil }) }},
		{Function: "Until", Parameter: "try", Call: func() error { return wait.Until(limited, backoff, nil) }},
	})
}
