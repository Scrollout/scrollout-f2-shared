package expect_test

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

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

func (r *recorder) Helper() {}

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
	refuse := func(call func() error) func(testing.TB) {
		return func(t testing.TB) {
			t.Helper()
			expect.RefuseAll(t, []expect.WrongCall{{Function: "F", Parameter: "p", Call: call}})
		}
	}
	const line = `{"time":"2026-12-30T00:00:00Z","level":"ERROR","service":"example","error":"a b"}`
	start := func(line, code string, faults ...string) func(testing.TB) {
		return expect.Start{Settings: []string{"LINE=" + line, "CODE=" + code}, Service: "example", Faults: faults}.LogsItsFaults
	}
	for name, test := range map[string]struct {
		use     func(testing.TB)
		isFault bool
	}{
		"NoError, nil":                 {func(t testing.TB) { t.Helper(); expect.NoError(t, nil) }, false},
		"NoError, error":               {func(t testing.TB) { t.Helper(); expect.NoError(t, errors.New("a")) }, true},
		"Equal":                        {func(t testing.TB) { t.Helper(); expect.Equal(t, "a", []int{1}, []int{1}) }, false},
		"Equal, other type":            {func(t testing.TB) { t.Helper(); expect.Equal(t, "a", int64(1), 1) }, true},
		"RefuseAll, error":             {refuse(func() error { return errors.New("parameter p: rule") }), false},
		"RefuseAll, panic":             {refuse(func() error { panic("parameter p: rule") }), false},
		"RefuseAll, other parameter":   {refuse(func() error { return errors.New("parameter q: rule") }), true},
		"RefuseAll, no error":          {refuse(func() error { return nil }), true},
		"RefuseAll, fault of the code": {refuse(func() error { _ = strings.Repeat("a", -1); return nil }), true},
		"KnownSenders": {func(t testing.TB) {
			t.Helper()
			expect.KnownSenders(t, `{"level":"INFO"}`+"\n"+`{"level":"WARN","sourceAddress":"a"}`)
		}, false},
		"KnownSenders, no sender": {func(t testing.TB) { t.Helper(); expect.KnownSenders(t, `{"level":"ERROR"}`) }, true},
		"Start":                   {start(line, "1", "a", "b"), false},
		"Start, other fault":      {start(line, "1", "a", "c"), true},
		"Start, other service":    {start(strings.Replace(line, "example", "other", 1), "1"), true},
		"Start, no error level":   {start(strings.Replace(line, "ERROR", "INFO", 1), "1"), true},
		"Start, no time":          {start(strings.Replace(line, `"time"`, `"x"`, 1), "1"), true},
		"Start, no JSON":          {start("panic: a", "1"), true},
		"Start, exit code 0":      {start(line, "0", "a"), true},
		"Start, exit code 2":      {start(line, "2", "a"), true},
	} {
		if faults := faultsOf(t, test.use); (len(faults) > 0) != test.isFault {
			t.Errorf("%s: got the faults %q", name, strings.Join(faults, "; "))
		}
	}
}
