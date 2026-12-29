package platform

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBackoffGrowsToItsLimit(t *testing.T) {
	t.Parallel()
	backoff := Backoff{First: time.Second, Max: 5 * time.Second}
	for range 200 {
		for _, limit := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second} {
			if wait := backoff.Next(); wait < 0 || wait > limit || backoff.limit != limit {
				t.Fatalf("wait %v, limit %v, want at most %v", wait, backoff.limit, limit)
			}
		}
		backoff.Reset()
	}
}

func TestWaitEndsWithTheContext(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := Wait(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("Wait = %v", err)
	}
	if err := Wait(t.Context(), time.Millisecond); err != nil {
		t.Errorf("Wait = %v", err)
	}
}
