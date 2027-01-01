package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func measured(t *testing.T) result {
	t.Helper()
	found, err := measure("testdata/example")
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestEachWrongAssertionIsReported(t *testing.T) {
	t.Parallel()
	faults := measured(t).faults
	content, err := os.ReadFile("testdata/example/example.go")
	if err != nil {
		t.Fatal(err)
	}
	// want finds the wanted faults in the comments of a file: line and a part of the text.
	want := regexp.MustCompile(`// want: (.+)$`)
	for index, line := range strings.Split(string(content), "\n") {
		_, text, _ := strings.Cut(want.FindString(line), ": ")
		wantFault(t, faults, index+1, text)
	}
}

// wantFault looks for the fault of one line of the example. Without a text, the line must have no fault.
func wantFault(t *testing.T, faults []string, line int, text string) {
	t.Helper()
	place := fmt.Sprintf("example.go:%d:", line)
	found := slices.IndexFunc(faults, func(fault string) bool { return strings.Contains(fault, place) })
	if text == "" {
		if found >= 0 {
			t.Errorf("not wanted: %s", faults[found])
		}
		return
	}
	if found < 0 || !strings.Contains(faults[found], text) {
		t.Errorf("line %d: no fault with %q in %q", line, text, faults)
	}
}

// The assertions, their bodies and the packages for tests do not count as functions.
func TestTheDensityIsTheAverageOfAllFunctions(t *testing.T) {
	t.Parallel()
	found := measured(t)
	// 13 functions of example.go, and Require.
	if found.functions != 14 || found.assertions != 28 {
		t.Errorf("got %d assertions in %d functions, want 28 in 14", found.assertions, found.functions)
	}
}

func TestTheDensityMustReachItsLimitAndTheLimitFollowsIt(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		functions, assertions int
		limit                 float64
		want                  string
	}{
		"equal":           {100, 23, 0.23, ""},
		"a little above":  {100, 27, 0.23, ""},
		"below":           {100, 22, 0.23, "below the limit"},
		"much above":      {100, 30, 0.23, "raise the limit"},
		"advice fits":     {63, 30, 0, "to 0.47"},
		"goal is reached": {100, 250, 2, ""},
		"above the goal":  {100, 1, 2.5, "from 0 to 2"},
		"negative":        {100, 1, -1, "from 0 to 2"},
		"no function":     {0, 0, 0, "no function"},
	} {
		err := checkLimit(result{functions: test.functions, assertions: test.assertions}, test.limit)
		if (err == nil) != (test.want == "") || err != nil && !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got %v, want %q", name, err, test.want)
		}
	}
}

func TestAModuleWithoutALimitIsRefused(t *testing.T) {
	t.Parallel()
	limits := "# a comment\nconfig-api\t0.23\nlog-filter\t0\n"
	if limit, err := limitOf(limits, "config-api"); err != nil || limit != 0.23 {
		t.Errorf("got %v, %v", limit, err)
	}
	for _, module := range []string{"other", "config"} {
		if _, err := limitOf(limits, module); err == nil {
			t.Errorf("%s has no limit, want an error", module)
		}
	}
	if _, err := limitOf("a\tx\n", "a"); err == nil {
		t.Error("x is no number, want an error")
	}
}

func TestAModuleThatDoesNotCompileIsRefused(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	for name, content := range map[string]string{"go.mod": "module broken\n\ngo 1.27.5\n", "a.go": "package broken\n\nvar a = b\n"} {
		if err := os.WriteFile(folder+"/"+name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if found, err := measure(folder); err == nil {
		t.Errorf("got %+v, want an error", found)
	}
}

func TestRun(t *testing.T) {
	t.Parallel()
	limits := filepath.Join(t.TempDir(), "limits.tsv")
	if err := os.WriteFile(limits, []byte("other\t0\nexample\t2\nabsent\t0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{limits, "testdata/other"}); err != nil {
		t.Errorf("a module without a fault: %v", err)
	}
	for name, test := range map[string]struct {
		arguments []string
		want      string
	}{
		"no folder":           {[]string{limits}, "usage: assertions "},
		"no file with limits": {[]string{"testdata/limits.tsv", "testdata/other"}, "testdata/limits.tsv"},
		"no limit":            {[]string{limits, "testdata"}, "the module testdata has no limit"},
		"absent folder":       {[]string{limits, "testdata/absent"}, "no such file or directory"},
		"wrong assertions":    {[]string{limits, "testdata/example"}, "example.go:"},
	} {
		if err := run(test.arguments); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got %v, want %q", name, err, test.want)
		}
	}
}
