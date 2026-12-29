package platform

import (
	"log/slog"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/expect"
)

func TestWrongParametersAreRefused(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	service := expect.Must(NewService(logger, ":0"))
	none := http.NotFoundHandler()
	second := func(_ any, err error) error { return err }
	next := func(first, limit time.Duration) func() error {
		return func() error { backoff := Backoff{First: first, Max: limit}; _ = backoff.Next(); return nil }
	}
	expect.RefuseAll(t, []expect.WrongCall{
		{Function: "NewConfig", Parameter: "lookup", Call: func() error { return NewConfig(nil).Err() }},
		{Function: "NewLogger", Parameter: "out", Call: func() error { _ = NewLogger(nil, "test", slog.LevelInfo); return nil }},
		{Function: "NewLogger", Parameter: "service", Call: func() error { _ = NewLogger(&strings.Builder{}, " ", slog.LevelInfo); return nil }},
		{Function: "Observe", Parameter: "logger", Call: func() error { return second(Observe(nil, ForwardedAddress, none, http.NotFound)) }},
		{Function: "Observe", Parameter: "sender", Call: func() error { return second(Observe(logger, nil, none, http.NotFound)) }},
		{Function: "Observe", Parameter: "next", Call: func() error { return second(Observe(logger, ForwardedAddress, nil, http.NotFound)) }},
		{Function: "Observe", Parameter: "next", Call: func() error { return second(Observe(logger, ForwardedAddress, http.HandlerFunc(nil), http.NotFound)) }},
		{Function: "Observe", Parameter: "fail", Call: func() error { return second(Observe(logger, ForwardedAddress, none, nil)) }},
		{Function: "NewService", Parameter: "logger", Call: func() error { return second(NewService(nil, ":8082")) }},
		{Function: "NewService", Parameter: "healthAddress", Call: func() error { return second(NewService(logger, "")) }},
		{Function: "NewService", Parameter: "healthAddress", Call: func() error { return second(NewService(logger, "8082")) }},
		{Function: "NewService", Parameter: "healthAddress", Call: func() error { return second(NewService(logger, ":65536")) }},
		{Function: "NewService", Parameter: "healthAddress", Call: func() error { return second(NewService(logger, ":")) }},
		{Function: "Serve", Parameter: "Address", Call: func() error {
			return service.Serve(Port{Address: "", Sender: ForwardedAddress, Handler: none, Fail: http.NotFound})
		}},
		{Function: "Serve", Parameter: "next", Call: func() error {
			return service.Serve(Port{Address: ":0", Sender: ForwardedAddress, Handler: nil, Fail: http.NotFound})
		}},
		{Function: "Serve", Parameter: "fail", Call: func() error {
			return service.Serve(Port{Address: ":0", Sender: ForwardedAddress, Handler: none, Fail: nil})
		}},
		{Function: "Go", Parameter: "task", Call: func() error { return service.Go(nil) }},
		{Function: "WithTrace", Parameter: "trace", Call: func() error { _ = WithTrace(t.Context(), Trace{}); return nil }},
		{Function: "PassTrace", Parameter: "r", Call: func() error { _ = PassTrace(nil); return nil }},
		{Function: "PassTrace", Parameter: "r", Call: func() error { _ = PassTrace(&http.Request{}); return nil }},
		{Function: "Backoff.Next", Parameter: "First", Call: next(0, time.Second)},
		{Function: "Backoff.Next", Parameter: "First", Call: next(-1, time.Second)},
		{Function: "Backoff.Next", Parameter: "Max", Call: next(time.Second, 0)},
		{Function: "Backoff.Next", Parameter: "Max", Call: next(time.Second, time.Millisecond)},
		{Function: "Backoff.Next", Parameter: "Max", Call: next(time.Second, math.MaxInt64)},
		{Function: "Wait", Parameter: "duration", Call: func() error { return Wait(t.Context(), -1) }},
	})
}

func TestASettingHasAName(t *testing.T) {
	t.Parallel()
	for name, read := range map[string]func(*Config){
		"Required": func(c *Config) { _ = c.Required("") },
		"Port":     func(c *Config) { _ = c.Port("") },
	} {
		config := NewConfig(func(string) (string, bool) { return "1", true })
		read(config)
		if err := config.Err(); err == nil || !strings.Contains(err.Error(), "parameter name:") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
