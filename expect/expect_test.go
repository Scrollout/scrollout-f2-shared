package expect_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/expect"
)

func TestMain(m *testing.M) {
	expect.Program(m, func() {
		_, _ = fmt.Println(os.Getenv("LINE"))
		os.Exit(expect.Must(strconv.Atoi(os.Getenv("CODE"))))
	})
}

// recorder is a test that notes its faults.
type recorder struct {
	testing.TB
	faults []string
}

func (*recorder) Helper() {}

func (r *recorder) Errorf(format string, values ...any) {
	r.faults = append(r.faults, fmt.Sprintf(format, values...))
}

// Fatal ends the function, as the real one does.
func (r *recorder) Fatal(values ...any) { r.Errorf("%s", fmt.Sprint(values...)); panic(r) }

// Fatalf ends the function, as the real one does.
func (r *recorder) Fatalf(format string, values ...any) { r.Errorf(format, values...); panic(r) }

// faultsOf gives the faults that a helper reports.
func faultsOf(t *testing.T, use func(testing.TB)) (faults []string) {
	t.Helper()
	noted := &recorder{TB: t}
	defer func() {
		faults = noted.faults
		if fault := recover(); fault != nil && fault != any(noted) {
			panic(fault)
		}
	}()
	use(noted)
	return nil
}

// A helper that accepts everything makes each test useless.
func TestEachHelperReportsAFault(t *testing.T) {
	t.Parallel()
	refuse := func(calls ...func() error) func(testing.TB) {
		return func(t testing.TB) {
			t.Helper()
			var all []expect.WrongCall
			for _, call := range calls {
				all = append(all, expect.WrongCall{Function: "F", Parameter: "p", Call: call})
			}
			expect.RefuseAll(t, all)
		}
	}
	refused, accepted := func() error { return errors.New("parameter p: rule") }, func() error { return nil }
	senders := func(lines ...string) func(testing.TB) {
		return func(t testing.TB) { t.Helper(); expect.KnownSenders(t, strings.Join(lines, "\n")) }
	}
	const line = `{"time":"2026-12-30T00:00:00Z","level":"ERROR","service":"example","error":"a b"}`
	start := func(line, code string, faults ...string) func(testing.TB) {
		return expect.Start{Settings: []string{"LINE=" + line, "CODE=" + code}, Service: "example", Faults: faults}.LogsItsFaults
	}
	for name, test := range map[string]struct {
		use    func(testing.TB)
		faults int
	}{
		"NoError, nil":                 {func(t testing.TB) { t.Helper(); expect.NoError(t, nil) }, 0},
		"NoError, error":               {func(t testing.TB) { t.Helper(); expect.NoError(t, errors.New("a")) }, 1},
		"Equal":                        {func(t testing.TB) { t.Helper(); expect.Equal(t, "a", []int{1, 2}, []int{1, 2}) }, 0},
		"Equal, other type":            {func(t testing.TB) { t.Helper(); expect.Equal(t, "a", int64(1), 1) }, 1},
		"Equal, other value":           {func(t testing.TB) { t.Helper(); expect.Equal(t, "a", []int{1, 2}, []int{1, 3}) }, 1},
		"RefuseAll, error":             {refuse(refused), 0},
		"RefuseAll, panic":             {refuse(func() error { panic("parameter p: rule") }), 0},
		"RefuseAll, other parameter":   {refuse(func() error { return errors.New("parameter q: rule") }), 1},
		"RefuseAll, no error":          {refuse(accepted, refused, accepted), 2},
		"RefuseAll, fault of the code": {refuse(func() error { _ = strings.Repeat("a", -1); return nil }), 1},
		"KnownSenders":                 {senders(`{"level":"INFO"}`, `{"level":"WARN","sourceAddress":"a"}`, `{"level":"ERROR","sourceAddress":"a"}`), 0},
		"KnownSenders, no sender":      {senders(`{"level":"WARN"}`, `{"level":"WARN","sourceAddress":"a"}`, `{"level":"ERROR"}`), 2},
		"Start":                        {start(line, "1", "a", "b"), 0},
		"Start, two lines":             {start(line+"\n"+strings.Replace(line, "a b", "c", 1), "1", "a", "c"), 0},
		"Start, other fault":           {start(line, "1", "a", "c"), 1},
		"Start, other service":         {start(strings.Replace(line, "example", "other", 1), "1"), 1},
		"Start, no error level":        {start(strings.Replace(line, "ERROR", "INFO", 1), "1"), 1},
		"Start, no time":               {start(strings.Replace(line, `"time"`, `"x"`, 1), "1"), 1},
		"Start, no JSON at the end":    {start(line+"\npanic: a", "1"), 1},
		"Start, exit code 0":           {start(line, "0", "a"), 1},
		"Start, exit code 2":           {start(line, "2", "a"), 1},
	} {
		if faults := faultsOf(t, test.use); len(faults) != test.faults {
			t.Errorf("%s: got the faults %q, want %d", name, faults, test.faults)
		}
	}
}

// runs gives the faults for a service with this answer of its health port and this exit code.
func runs(t *testing.T, status, code int, used *bool) []string {
	t.Helper()
	port := expect.FreePort(t)
	return faultsOf(t, func(t testing.TB) {
		t.Helper()
		expect.Running(t, port, func(ctx context.Context) int {
			if status == 0 {
				return code
			}
			server := &http.Server{Addr: "127.0.0.1:" + port, ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(
				func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })}
			go func() { <-ctx.Done(); _ = server.Close() }()
			_ = server.ListenAndServe()
			return code
		}, func() { *used = true })
	})
}

func TestARunningServiceIsReadyAndStopsInOrder(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		status, code    int
		isUsed, isFault bool
	}{
		"good":               {http.StatusOK, 0, true, false},
		"exit code 1":        {http.StatusOK, 1, true, true},
		"ends at once":       {0, 0, false, true},
		"ends with an error": {0, 1, false, true},
	} {
		used := false
		faults := runs(t, test.status, test.code, &used)
		if used != test.isUsed || (len(faults) > 0) != test.isFault {
			t.Errorf("%s: used = %t, faults %q", name, used, faults)
		}
	}
}

// Without the check of the status, a test would start before the service.
func TestAServiceThatIsNotReadyIsNotUsed(t *testing.T) {
	t.Parallel()
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// An open connection would stop the clock of synctest.
		w.Header().Set("Connection", "close")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer health.Close()
	_, port, _ := strings.Cut(health.Listener.Addr().String(), ":")
	synctest.Test(t, func(t *testing.T) {
		used := false
		faults := faultsOf(t, func(t testing.TB) {
			t.Helper()
			expect.Running(t, port, func(ctx context.Context) int { <-ctx.Done(); return 0 }, func() { used = true })
		})
		if used || len(faults) != 1 || !strings.Contains(faults[0], "503") {
			t.Errorf("used = %t, faults %q", used, faults)
		}
	})
}

func TestAServiceIsUsedOnlyAfterAGoodAnswer(t *testing.T) {
	t.Parallel()
	port, answers := expect.FreePort(t), 0
	start := func(ctx context.Context) int {
		server := &http.Server{Addr: "127.0.0.1:" + port, ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(
			func(w http.ResponseWriter, _ *http.Request) {
				answers++
				if answers < 3 {
					w.WriteHeader(http.StatusServiceUnavailable)
				}
			})}
		go func() { <-ctx.Done(); _ = server.Close() }()
		_ = server.ListenAndServe()
		return 0
	}
	expect.Running(t, port, start, func() { expect.Equal(t, "answers before the first use", answers, 3) })
}

// Another program that asks for any free port must not get it before the service starts.
func TestAFreePortStaysFree(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for range 100 {
		port := expect.FreePort(t)
		number, err := strconv.Atoi(port)
		if err != nil || number < 20000 || number > 29999 || seen[port] {
			t.Errorf("port %s, %v, a second time: %t", port, err, seen[port])
		}
		seen[port] = true
	}
}

func TestWrongParameters(t *testing.T) {
	t.Parallel()
	start := func(context.Context) int { return 0 }
	use := func() { t.Error("use runs after a wrong parameter") }
	expect.RefuseAll(t, []expect.WrongCall{
		{Function: "Program", Parameter: "m", Call: func() error { expect.Program(nil, use); return nil }},
		{Function: "Program", Parameter: "main", Call: func() error { expect.Program(new(testing.M), nil); return nil }},
		{Function: "Running", Parameter: "healthPort", Call: func() error { expect.Running(t, "", start, use); return nil }},
		{Function: "Running", Parameter: "start", Call: func() error { expect.Running(t, "1", nil, use); return nil }},
		{Function: "Running", Parameter: "use", Call: func() error { expect.Running(t, "1", start, nil); return nil }},
	})
}
