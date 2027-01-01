package main

import (
	"fmt"
	"os"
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
		place := fmt.Sprintf("example.go:%d:", index+1)
		found := slices.IndexFunc(faults, func(fault string) bool { return strings.Contains(fault, place) })
		text := want.FindStringSubmatch(line)
		switch {
		case len(text) == 0 && found >= 0:
			t.Errorf("not wanted: %s", faults[found])
		case len(text) > 0 && (found < 0 || !strings.Contains(faults[found], text[1])):
			t.Errorf("line %d: no fault with %q in %q", index+1, text[1], faults)
		default:
			// The line and the faults agree.
		}
	}
}

// The assertions, their bodies and the packages for tests do not count as functions.
func TestTheDensityIsTheAverageOfAllFunctions(t *testing.T) {
	t.Parallel()
	found := measured(t)
	// 14 functions of example.go, and Require.
	if found.functions != 15 || found.assertions != 34 {
		t.Errorf("got %d assertions in %d functions, want 34 in 15", found.assertions, found.functions)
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

func TestTheCheckOfAModule(t *testing.T) {
	t.Parallel()
	limits := t.TempDir() + "/limits.tsv"
	if err := os.WriteFile(limits, []byte("example\t2\nother\t0\nabsent\t0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		arguments    []string
		output, want string
	}{
		"good module":      {[]string{limits, "testdata/other"}, "0 assertions in 1 functions: 0.00 for each. Limit: 0.00, goal: 2.\n", ""},
		"wrong assertions": {[]string{limits, "testdata/example"}, "34 assertions in 15 functions: 2.27 for each. Limit: 2.00, goal: 2.\n", "is never nil"},
		"no limit":         {[]string{limits, "testdata"}, "", "testdata has no limit"},
		"no module":        {[]string{limits, "testdata/absent"}, "", "no such file"},
		"no limits":        {[]string{limits + "x", "testdata/other"}, "", "no such file"},
		"one argument":     {[]string{limits}, "", "usage: assertions"},
	} {
		var out strings.Builder
		err := run(test.arguments, &out)
		if out.String() != test.output || (err == nil) != (test.want == "") || err != nil && !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: output %q, error %v", name, &out, err)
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
