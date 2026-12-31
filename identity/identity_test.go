package identity_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Scrollout/scrollout-f2-shared/expect"
	"github.com/Scrollout/scrollout-f2-shared/identity"
	"github.com/Scrollout/scrollout-f2-shared/platform"
)

// call gives the status, or 0 without an answer. The caller has the trace of the example in W3C Trace Context.
func call(t *testing.T, client *http.Client, address string) int {
	t.Helper()
	caller := http.Header{"Traceparent": {"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"}}
	trace := platform.WithTrace(t.Context(), platform.TraceFromHeader(caller))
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
			if strings.HasPrefix(r.Header.Get("Traceparent"), "00-4bf92f3577b34da6a3ce929d0e0e4736-") {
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
		expect.Equal(t, "calls with the trace of the caller", traced.Load(), wantCalls)
		provider.Close()
	}
}
