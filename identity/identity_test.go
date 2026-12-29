package identity_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Scrollout/scrollout-f2-shared/expect"
	"github.com/Scrollout/scrollout-f2-shared/identity"
	"github.com/Scrollout/scrollout-f2-shared/platform"
)

// call gives the status, or 0 without an answer.
func call(t *testing.T, client *http.Client, address string) int {
	t.Helper()
	trace := platform.WithTrace(t.Context(), platform.NewTrace())
	response, err := client.Do(expect.Must(http.NewRequestWithContext(trace, http.MethodGet, address, http.NoBody)))
	if err != nil {
		return 0
	}
	expect.NoError(t, response.Body.Close())
	return response.StatusCode
}

func TestFiveFailuresStopTheCalls(t *testing.T) {
	t.Parallel()
	for status, wantCalls := range map[int]int64{http.StatusInternalServerError: 5, http.StatusServiceUnavailable: 5, http.StatusNotFound: 8} {
		var calls, traced atomic.Int64
		provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = calls.Add(1)
			if r.Header.Get("Traceparent") != "" {
				_ = traced.Add(1)
			}
			w.WriteHeader(status)
		}))
		client := &http.Client{Transport: identity.NewTransport()}
		for index := range int64(8) {
			want := status
			if index >= wantCalls {
				want = 0
			}
			expect.Equal(t, "status", call(t, client, provider.URL), want)
		}
		expect.Equal(t, "calls", calls.Load(), wantCalls)
		expect.Equal(t, "calls with a trace", traced.Load(), wantCalls)
		provider.Close()
	}
}
