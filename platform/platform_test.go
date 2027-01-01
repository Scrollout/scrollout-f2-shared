package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/assert"
	"github.com/Scrollout/scrollout-f2-shared/expect"
	"github.com/Scrollout/scrollout-f2-shared/wait"
)

const (
	knownTrace  = "4bf92f3577b34da6a3ce929d0e0e4736"
	knownParent = "00-" + knownTrace + "-00f067aa0ba902b7-01"
)

func TestConfigNamesAllFaultsWithoutValues(t *testing.T) {
	t.Parallel()
	values := map[string]string{"F2_LOG_LEVEL": "s3cret", "F2_EMPTY": " ", "F2_PORT": "s3cret"}
	config := NewConfig(func(name string) (string, bool) { value, found := values[name]; return value, found })
	_ = config.Required("F2_EMPTY")
	_ = config.Required("F2_ABSENT")
	_ = config.LogLevel()
	_ = config.Port("F2_PORT")
	text := config.Err().Error()
	for _, name := range []string{"F2_EMPTY", "F2_ABSENT", "F2_LOG_LEVEL", "F2_PORT"} {
		if !strings.Contains(text, name) {
			t.Errorf("%q does not name %s", text, name)
		}
	}
	if strings.Contains(text, "s3cret") {
		t.Errorf("%q has a value", text)
	}
}

func TestTheLogLevelHasADefault(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]slog.Level{"": slog.LevelInfo, "warn": slog.LevelWarn} {
		config := NewConfig(func(string) (string, bool) { return value, true })
		if got := config.LogLevel(); got != want || config.Err() != nil {
			t.Errorf("%q: %v, %v", value, got, config.Err())
		}
	}
}

func TestPortIsANumberOfTheEnvironment(t *testing.T) {
	t.Parallel()
	//nolint:gocritic // mapKey: the space is the fault that the test needs.
	for value, want := range map[string]string{"8080": ":8080", "1": ":1", "65535": ":65535", "": "", "0": "", "65536": "", "-1": "", "http": "", "8080 ": "", "+80": ""} {
		config := NewConfig(func(string) (string, bool) { return value, true })
		got, err := config.Port("F2_PORT"), config.Err()
		if got != want || (err == nil) != (want != "") {
			t.Errorf("port %q: %q, %v", value, got, err)
		}
	}
}

// A wrong header must not end the trace: the request gets a new one.
func TestEachCallHasATrace(t *testing.T) {
	t.Parallel()
	for name, header := range map[string]http.Header{
		"no header": {}, "wrong header": {"Traceparent": {"00-x"}}, "two headers": {"Traceparent": {knownParent, knownParent}},
	} {
		passed := make(http.Header)
		TraceFromHeader(header).setHeader(passed)
		if trace, valid := parseParent(passed.Get("Traceparent")); !valid || trace.TraceID() == knownTrace {
			t.Errorf("%s: the next service gets %q", name, passed.Get("Traceparent"))
		}
	}
	sent := PassTrace(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	if _, valid := parseParent(sent.Header.Get("Traceparent")); !valid {
		t.Errorf("a call outside a request has the header %q", sent.Header.Get("Traceparent"))
	}
}

func TestParseParent(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		value string
		valid bool
	}{
		"example of the standard":         {knownParent, true},
		"later version":                   {"01" + knownParent[2:], true},
		"later version with one field":    {"01" + knownParent[2:] + "-x", true},
		"later version, no hyphen":        {"01" + knownParent[2:] + "x", false},
		"version 00 with one more field":  {knownParent + "-x", false},
		"version ff":                      {"ff" + knownParent[2:], false},
		"upper case":                      {strings.ToUpper(knownParent), false},
		"trace ID of zeros":               {"00-" + strings.Repeat("0", 32) + "-00f067aa0ba902b7-01", false},
		"parent ID of zeros":              {"00-" + knownTrace + "-0000000000000000-01", false},
		"hyphen at a wrong place":         {"00-" + knownTrace[:31] + "-a00f067aa0ba902b7-01", false},
		"too short":                       {knownParent[:54], false},
		"empty":                           {"", false},
		"line break instead of the flags": {knownParent[:53] + "\r\n", false},
	}
	for name, test := range tests {
		_ = t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, valid := parseParent(test.value); valid != test.valid {
				t.Errorf("valid = %v", valid)
			}
		})
	}
}

func FuzzParseParent(f *testing.F) {
	f.Add(knownParent)
	f.Add("01" + knownParent[2:] + "-x")
	f.Fuzz(func(t *testing.T, value string) {
		trace, valid := parseParent(value)
		if !valid {
			return
		}
		header := http.Header{}
		trace.setHeader(header)
		if again, ok := parseParent(header.Get("Traceparent")); !ok || again != trace {
			t.Errorf("%q does not survive a second read", value)
		}
	})
}

func TestTraceContinuesWithAnOwnSpan(t *testing.T) {
	t.Parallel()
	in := http.Header{"Traceparent": {knownParent}, "Tracestate": {"a=1", "b=2"}}
	out := http.Header{}
	TraceFromHeader(in).setHeader(out)
	parent := out.Get("Traceparent")
	if !strings.HasPrefix(parent, "00-"+knownTrace+"-") || !strings.HasSuffix(parent, "-01") || parent == knownParent {
		t.Errorf("Traceparent = %q", parent)
	}
	if state := out.Get("Tracestate"); state != "a=1,b=2" {
		t.Errorf("Tracestate = %q", state)
	}
}

func TestOnlyALongStateIsDropped(t *testing.T) {
	t.Parallel()
	for size, want := range map[int]int{maxState: maxState, maxState + 1: 0} {
		trace := TraceFromHeader(http.Header{"Traceparent": {knownParent}, "Tracestate": {"a=" + strings.Repeat("b", size-2)}})
		expect.Equal(t, "length of the state", len(trace.state), want)
	}
}

func TestObserveLogsTheAnswerWithoutTheQuery(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	logger := NewLogger(&out, "test", slog.LevelInfo)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /things/{name}", func(w http.ResponseWriter, r *http.Request) {
		logger.InfoContext(r.Context(), "line one\nline two")
		w.WriteHeader(http.StatusTeapot)
	})
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/things/x?code=s3cret", http.NoBody)
	request.Header.Set("Traceparent", knownParent)
	expect.Must(Observe(logger, ForwardedAddress, mux, http.NotFound)).ServeHTTP(httptest.NewRecorder(), request)

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || strings.Contains(out.String(), "s3cret") {
		t.Fatalf("log = %q", out.String())
	}
	for _, line := range lines {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		if entry["traceId"] != knownTrace || entry["service"] != "test" {
			t.Errorf("entry = %v", entry)
		}
	}
	if !strings.Contains(lines[1], `"route":"GET /things/{name}","status":418`) {
		t.Errorf("answer = %q", lines[1])
	}
}

// freeAddress finds a port that nothing uses.
func freeAddress(t *testing.T) string { t.Helper(); return "127.0.0.1:" + expect.FreePort(t) }

// status returns 0 if nothing answers.
func status(ctx context.Context, t *testing.T, url string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 5 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return 0
	}
	_ = response.Body.Close()
	return response.StatusCode
}

func waitForStatus(t *testing.T, url string, want int) {
	t.Helper()
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	if err := wait.Until(ctx, wait.Backoff{First: 10 * time.Millisecond, Max: 100 * time.Millisecond}, func(ctx context.Context) error {
		if got := status(ctx, t, url); got != want {
			return fmt.Errorf("status %d", got)
		}
		return nil
	}); err != nil {
		t.Fatalf("%s does not answer %d: %v", url, want, err)
	}
}

func TestServiceStopsInOrder(t *testing.T) {
	t.Parallel()
	health, api := freeAddress(t), freeAddress(t)
	service := expect.Must(NewService(slog.New(slog.DiscardHandler), health))
	service.drain = 500 * time.Millisecond

	started, finish, answered := make(chan struct{}), make(chan struct{}), make(chan struct{})
	expect.NoError(t, service.Serve(Port{Address: api, Sender: ForwardedAddress, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-finish
		w.WriteHeader(http.StatusAccepted)
		close(answered)
	}), Fail: http.NotFound}))
	taskEnded := false
	expect.NoError(t, service.Go(func(ctx context.Context) error {
		<-ctx.Done()
		select {
		case <-answered:
		default:
			t.Error("the task ends before the open request")
		}
		taskEnded = true
		return ctx.Err()
	}))

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ended := make(chan error, 1)
	go func() { ended <- service.Run(ctx) }()
	waitForStatus(t, "http://"+health+"/readyz", http.StatusOK)

	answer := make(chan int, 1)
	go func() { answer <- status(t.Context(), t, "http://"+api) }()
	<-started
	stop()
	waitForStatus(t, "http://"+health+"/readyz", http.StatusServiceUnavailable)
	if got := status(t.Context(), t, "http://"+health+"/healthz"); got != http.StatusOK {
		t.Errorf("a stopping service is not healthy: %d", got)
	}
	// The health port closes first, so the service now waits only for the open request.
	waitForStatus(t, "http://"+health+"/healthz", 0)
	close(finish)
	if got := <-answer; got != http.StatusAccepted {
		t.Errorf("the open request got %d", got)
	}
	if err := <-ended; err != nil || !taskEnded {
		t.Errorf("Run = %v, task ended = %v", err, taskEnded)
	}
	if got := status(t.Context(), t, "http://"+api); got != 0 {
		t.Errorf("the port is still open: %d", got)
	}
}

func TestServiceStopsAfterAFault(t *testing.T) {
	t.Parallel()
	fault := errors.New("fault")
	service := expect.Must(NewService(slog.New(slog.DiscardHandler), freeAddress(t)))
	expect.NoError(t, service.Go(func(context.Context) error { return fault }))
	if err := service.Run(t.Context()); !errors.Is(err, fault) {
		t.Errorf("Run = %v", err)
	}
}

// A task that ends without an error does its work no more, so the platform must start the service again.
func TestATaskThatEndsTooEarlyStopsTheService(t *testing.T) {
	t.Parallel()
	service := expect.Must(NewService(slog.New(slog.DiscardHandler), freeAddress(t)))
	expect.NoError(t, service.Go(func(context.Context) error { return nil }))
	if err := service.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "ended too early") {
		t.Errorf("Run = %v", err)
	}
}

// A task that does not stop must not stop the end of the process, and the faults of the other parts stay in the result.
func TestTheWaitForTheEndOfEachPartHasALimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fault := errors.New("fault")
		results := make(chan error, 1)
		results <- fault
		began := time.Now()
		err := collect(results, 2, 20*time.Second)
		if !errors.Is(err, fault) || !strings.Contains(err.Error(), "did not stop in time") {
			t.Errorf("collect = %v", err)
		}
		expect.Equal(t, "wait", time.Since(began), 20*time.Second)
	})
}

// A port that stops working is a fault, and only an orderly stop is none.
func TestOnlyAClosedServerIsNoFault(t *testing.T) {
	t.Parallel()
	fault := errors.New("fault")
	expect.Equal(t, "closed server", ignoreClosed(http.ErrServerClosed), error(nil))
	expect.Equal(t, "fault of a port", ignoreClosed(fault), fault)
}

// A failed assertion in a task must not end the process at once: the other parts still end in order.
func TestAFailedAssertionInATaskStopsTheService(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	service := expect.Must(NewService(NewLogger(&log, "test", slog.LevelInfo), freeAddress(t)))
	otherEnded := false
	expect.NoError(t, service.Go(func(ctx context.Context) error {
		<-ctx.Done()
		otherEnded = true
		return ctx.Err()
	}))
	expect.NoError(t, service.Go(func(context.Context) error {
		assert.Require(errors.New("parameter example: set a value"))
		return nil
	}))
	if err := service.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "parameter example: set a value") || !otherEnded {
		t.Errorf("Run = %v, the other task ended = %v", err, otherEnded)
	}
	if text := log.String(); !strings.Contains(text, `"msg":"unexpected fault"`) || !strings.Contains(text, "platform_test.go") {
		t.Errorf("the log does not name the place of the fault: %s", text)
	}
}

func TestServiceNeedsAFreePort(t *testing.T) {
	t.Parallel()
	address := freeAddress(t)
	service := expect.Must(NewService(slog.New(slog.DiscardHandler), address))
	expect.NoError(t, service.Serve(Port{Address: address, Sender: ForwardedAddress, Handler: http.NotFoundHandler(), Fail: http.NotFound}))
	if err := service.Run(t.Context()); err == nil {
		t.Error("two servers use one port")
	}
}

// Each error entry of a request says who sent it. Other entries stay short.
func TestAnErrorEntryNamesTheSender(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	logger := NewLogger(&out, "test", slog.LevelInfo)
	handler := expect.Must(Observe(logger, ForwardedAddress, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		logger.InfoContext(r.Context(), "info")
		logger.WarnContext(r.Context(), "unknown person")
		known := WithAccount(r.Context(), "7")
		logger.ErrorContext(known, "known person")
		logger.WarnContext(known, "own value", slog.String("sourceAddress", "x"), slog.String("account", "8"))
	}), http.NotFound))
	for _, forwarded := range []string{"", "192.0.2.6, 192.0.2.7"} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		request.RemoteAddr = "192.0.2.1:1234"
		if forwarded != "" {
			request.Header.Set("X-Forwarded-For", forwarded)
		}
		handler.ServeHTTP(httptest.NewRecorder(), request)
	}
	logger.WarnContext(t.Context(), "no request")
	var got []string
	for text := range strings.Lines(out.String()) {
		var entry map[string]any
		if err := json.Unmarshal([]byte(text), &entry); err != nil {
			t.Fatal(err)
		}
		if entry["msg"] != "request answered" {
			got = append(got, fmt.Sprint(entry["msg"], " ", entry["sourceAddress"], " ", entry["account"], " ", strings.Count(text, "sourceAddress")))
		}
	}
	want := []string{
		"info <nil> <nil> 0", "unknown person 192.0.2.1 <nil> 1", "known person 192.0.2.1 7 1", "own value x 8 1",
		"info <nil> <nil> 0", "unknown person 192.0.2.7 <nil> 1", "known person 192.0.2.7 7 1", "own value x 8 1",
		"no request <nil> <nil> 0",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got the entries %q, want %q", got, want)
	}
}

// One place answers each unexpected fault. The caller gets a general text, and only the log has the cause.
func TestAnUnexpectedFaultGetsAGeneralAnswer(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	fail := func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "general text", http.StatusInternalServerError)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	recorder := httptest.NewRecorder()
	expect.Must(Observe(NewLogger(&out, "test", slog.LevelInfo), ForwardedAddress, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("cause") }), fail)).
		ServeHTTP(recorder, request)
	if got := recorder.Body.String(); recorder.Code != http.StatusInternalServerError || got != "general text\n" {
		t.Errorf("answer: %d %q", recorder.Code, got)
	}
	for _, want := range []string{`"level":"ERROR"`, `"fault":"cause"`, "platform_test.go", `"sourceAddress":"192.0.2.1"`, `"status":500`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the log has no %s: %s", want, out.String())
		}
	}
}

// Half an answer must not look complete, so the connection ends.
func TestAFaultAfterTheStartEndsTheConnection(t *testing.T) {
	t.Parallel()
	for name, begin := range map[string]func(http.ResponseWriter){
		"status":                   func(w http.ResponseWriter) { w.WriteHeader(http.StatusOK) },
		"content without a status": func(w http.ResponseWriter) { _ = expect.Must(w.Write([]byte("half"))) },
	} {
		_ = t.Run(name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			defer func() {
				fault := recover()
				if err, isError := fault.(error); !isError || !errors.Is(err, http.ErrAbortHandler) {
					t.Errorf("fault = %v", fault)
				}
				if !strings.Contains(out.String(), `"fault":"cause"`) {
					t.Errorf("the log has no cause: %s", out.String())
				}
			}()
			handler := expect.Must(Observe(NewLogger(&out, "test", slog.LevelInfo), ForwardedAddress, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				begin(w)
				panic("cause")
			}), http.NotFound))
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
		})
	}
}

// A successful login leaves a line with the person and the address. Without a person, the line stays short.
func TestTheAnswerOfAKnownPersonNamesThem(t *testing.T) {
	t.Parallel()
	for account, want := range map[string]bool{"7": true, "": false} {
		var out bytes.Buffer
		handler := expect.Must(Observe(NewLogger(&out, "test", slog.LevelInfo), ForwardedAddress, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			*r = *r.WithContext(WithAccount(r.Context(), account))
		}), http.NotFound))
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
		if got := strings.Contains(out.String(), `"account":"7","sourceAddress":"192.0.2.1"`); got != want || strings.Contains(out.String(), `"account":""`) {
			t.Errorf("account %q: %s", account, out.String())
		}
	}
}

// The log and the record of a change need an address, so no other text of a header gets there.
func TestTheForwardedAddressIsAnIPAddress(t *testing.T) {
	t.Parallel()
	for forwarded, want := range map[string]string{
		"": "192.0.2.1", "192.0.2.6, 192.0.2.7": "192.0.2.7", "2001:db8::7": "2001:db8::7", "192.0.2.7, ": "192.0.2.1", "192.0.2.7, x": "192.0.2.1",
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		request.Header.Set("X-Forwarded-For", forwarded)
		if got := ForwardedAddress(request); got != want {
			t.Errorf("%q: %s, want %s", forwarded, got, want)
		}
	}
}
