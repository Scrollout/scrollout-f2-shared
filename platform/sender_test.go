package platform

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Scrollout/scrollout-f2-shared/expect"
)

// A service without a proxy in front of it must not believe a header of the sender.
func TestAHeaderDoesNotChangeTheAddressOfTheConnection(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	logger := NewLogger(&out, "test", slog.LevelInfo)
	handler := expect.Must(Observe(logger, ConnectionAddress, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		logger.WarnContext(r.Context(), "warning")
	}), http.NotFound))
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	request.Header.Set("X-Forwarded-For", "192.0.2.7")
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if !strings.Contains(out.String(), `"sourceAddress":"192.0.2.1"`) || strings.Contains(out.String(), "192.0.2.7") {
		t.Errorf("log = %s", out.String())
	}
}

// The address of a Unix socket has no port. It must stay in the log as it is.
func TestTheHostOfAnAddress(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]string{"192.0.2.1:25": "192.0.2.1", "[2001:db8::1]:25": "2001:db8::1", "192.0.2.1": "192.0.2.1", "@": "@"} {
		expect.Equal(t, "host of "+address, HostOf(address), want)
	}
}
