// Package identity calls the identity provider.
package identity

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/sony/gobreaker/v2"

	"github.com/Scrollout/scrollout-f2-shared/platform"
)

// transport stops the calls for a moment after five failures in a row. So a request does not wait for a provider that is away.
type transport struct {
	circuit *gobreaker.CircuitBreaker[*http.Response]
}

var errServerFault = errors.New("fault of the server")

// NewTransport gives the calls of one client their own circuit breaker, and passes the trace on.
func NewTransport() http.RoundTripper {
	//nolint:bodyclose // The caller closes the body of each answer.
	return &transport{gobreaker.NewCircuitBreaker[*http.Response](gobreaker.Settings{
		Name:        "identity provider",
		Timeout:     5 * time.Second,
		ReadyToTrip: func(counts gobreaker.Counts) bool { return counts.ConsecutiveFailures >= 5 },
		IsExcluded:  func(err error) bool { return errors.Is(err, context.Canceled) },
	})}
}

func (t *transport) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := t.circuit.Execute(func() (*http.Response, error) {
		response, err := http.DefaultTransport.RoundTrip(platform.PassTrace(r))
		if err == nil && response.StatusCode >= http.StatusInternalServerError {
			err = errServerFault
		}
		return response, err
	})
	if errors.Is(err, errServerFault) {
		// The OIDC library reads the status itself.
		return response, nil
	}
	return response, err
}
