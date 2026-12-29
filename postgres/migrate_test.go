package postgres

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/expect"
)

var errAway = errors.New("away")

// waitFor gives the number of tries. PostgreSQL answers from the given try on.
func waitFor(ctx context.Context, answersFrom int) (tries int, err error) {
	err = waitForDatabase(ctx, slog.New(slog.DiscardHandler), func(context.Context) error {
		tries++
		if tries < answersFrom {
			return errAway
		}
		return nil
	})
	return tries, err
}

func TestTheMigrationStartsOnlyAfterAnAnswer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		for _, answersFrom := range []int{1, 2, 3, connectTries} {
			tries, err := waitFor(t.Context(), answersFrom)
			expect.NoError(t, err)
			expect.Equal(t, "tries", tries, answersFrom)
		}
		if tries, err := waitFor(t.Context(), connectTries+1); !errors.Is(err, errAway) || tries != connectTries {
			t.Errorf("after %d tries: %v", tries, err)
		}
	})
}

func TestTheWaitForPostgreSQLEndsWithTheContext(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
		defer stop()
		if tries, err := waitFor(ctx, connectTries+1); !errors.Is(err, context.DeadlineExceeded) || tries == connectTries {
			t.Errorf("after %d tries: %v", tries, err)
		}
	})
}
