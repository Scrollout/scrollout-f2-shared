package expect

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

// With this setting, the test program is the tested program itself. So a test sees the output and the exit code of main.
const runMain = "F2_TEST_RUN_MAIN"

// Program is the function TestMain of a program: it runs the tests, or main for Start.
func Program(m *testing.M, main func()) {
	assert.Require(errors.Join(assert.Present("m", m), assert.Present("main", main)))
	if os.Getenv(runMain) != "" {
		main()
		return
	}
	// The package testing keeps the result, and ends the program with it.
	_ = m.Run()
}

// Start is one start of the program that must fail.
type Start struct {
	Arguments []string
	Settings  []string
	// Service is the name in the log, and Faults are parts of the errors there.
	Service string
	Faults  []string
}

// Output runs the program only with these settings, until it ends with an error. It gives all output.
func (s Start) Output(t testing.TB) string {
	t.Helper()
	command := exec.CommandContext(t.Context(), os.Args[0], s.Arguments...) //nolint:gosec // The test program itself.
	// In a run that measures coverage, Go adds a warning to the output if it has no folder for its result.
	// In a run that measures the tested paths, the program writes its paths to the same folder as this test.
	command.Env = append([]string{runMain + "=yes", "GOCOVERDIR=" + t.TempDir(), "CRAP_PATHS=" + os.Getenv("CRAP_PATHS")}, s.Settings...)
	output, err := command.CombinedOutput()
	if ended, found := errors.AsType[*exec.ExitError](err); !found || ended.ExitCode() != 1 {
		t.Fatalf("%v ended with %v: %s", s.Arguments, err, output)
	}
	return string(output)
}

// LogsItsFaults needs one JSON object in each line, also in the last one, and each fault in one of them.
func (s Start) LogsItsFaults(t testing.TB) {
	t.Helper()
	var texts strings.Builder
	for line := range strings.Lines(s.Output(t)) {
		var entry struct {
			Time    time.Time `json:"time"`
			Level   string    `json:"level"`
			Service string    `json:"service"`
			Error   string    `json:"error"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("%q is not a JSON object: %v", line, err)
		}
		if entry.Time.IsZero() || entry.Level != "ERROR" || entry.Service != s.Service {
			t.Errorf("got the line %s", line)
		}
		_, _ = texts.WriteString(entry.Error)
	}
	errorText := texts.String()
	for _, fault := range s.Faults {
		if !strings.Contains(errorText, fault) {
			t.Errorf("%q does not name %s", errorText, fault)
		}
	}
}
