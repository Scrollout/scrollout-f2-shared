package postgres

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/sony/gobreaker/v2"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

// AskTime is the limit for one question. PostgreSQL has its own limit, but applies it only while it still answers.
// After this time, the driver closes the connection, and the next question gets a new one.
const AskTime = 5 * time.Second

// Guard is a circuit breaker. While PostgreSQL is away, each request then gets its answer at once,
// not after the time limit of a connection.
type Guard struct {
	circuit *gobreaker.CircuitBreaker[struct{}]
}

// NewGuard stops the questions after five failures in a row, and tries again after the pause.
// The function isAway says which errors are failures: an answer such as "not found" is none.
func NewGuard(pause time.Duration, isAway func(error) bool) (*Guard, error) {
	if err := errors.Join(assert.Parameter("pause", pause > 0, "set a time above 0"), assert.Present("isAway", isAway)); err != nil {
		return nil, err
	}
	return &Guard{gobreaker.NewCircuitBreaker[struct{}](gobreaker.Settings{
		Name:         "PostgreSQL",
		Timeout:      pause,
		ReadyToTrip:  func(counts gobreaker.Counts) bool { return counts.ConsecutiveFailures >= 5 },
		IsExcluded:   func(err error) bool { return errors.Is(err, context.Canceled) },
		IsSuccessful: func(err error) bool { return !isAway(err) },
	})}, nil
}

// Ask sends one question to PostgreSQL through the circuit breaker. The question must use the given context.
func (g *Guard) Ask(ctx context.Context, question func(context.Context) error) error {
	if err := assert.Present("question", question); err != nil {
		return err
	}
	_, err := g.circuit.Execute(func() (struct{}, error) {
		limited, cancel := context.WithTimeout(ctx, AskTime)
		defer cancel()
		return struct{}{}, question(limited)
	})
	return err
}

// IsAway says that PostgreSQL does not answer, or cannot answer now.
func IsAway(err error) bool {
	if _, found := errors.AsType[*pgconn.ConnectError](err); found || pgconn.Timeout(err) {
		return true
	}
	if fault, found := errors.AsType[*pgconn.PgError](err); found {
		// Classes of PostgreSQL: connection, resources, stopped by the operator.
		return slices.ContainsFunc([]string{"08", "53", "57"}, func(class string) bool { return strings.HasPrefix(fault.Code, class) })
	}
	_, found := errors.AsType[net.Error](err)
	return found || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// IsStopped says that the circuit breaker did not send the question.
func IsStopped(err error) bool {
	return errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests)
}
