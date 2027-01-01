package main

import (
	"bytes"
	_ "embed"
	"strings"
	"testing"
)

//go:embed testdata/sql.txt
var withSQL string

//go:embed testdata/no-sql.txt
var withoutSQL string

func TestEachLineHasSQL(t *testing.T) {
	t.Parallel()
	for line := range strings.SplitSeq(strings.TrimSpace(withSQL), "\n") {
		if len(find(line)) == 0 {
			t.Errorf("no SQL found: %s", line)
		}
	}
}

func TestNoLineHasSQL(t *testing.T) {
	t.Parallel()
	for line := range strings.SplitSeq(strings.TrimSpace(withoutSQL), "\n") {
		if found := find(line); len(found) > 0 {
			t.Errorf("this is no SQL: %s: %v", line, found)
		}
	}
}

func TestReport(t *testing.T) {
	t.Parallel()
	report := &bytes.Buffer{}
	found, err := check(strings.NewReader("testdata/generated.txt\n"), report)
	if err != nil || found == 0 {
		t.Errorf("found %d, error %v", found, err)
	}
	for _, want := range []string{"testdata/generated.txt:5: ", "testdata/generated.txt:14: "} {
		if !strings.Contains(report.String(), want) {
			t.Errorf("no report for %s: %s", want, report)
		}
	}
}

// Without the right exit code, the check would pass in spite of its findings.
func TestTheExitCode(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		files, report string
		code          int
	}{
		"no SQL":  {"testdata/no-sql.txt\n", "", 0},
		"SQL":     {"testdata/generated.txt\n", "testdata/generated.txt:5: ", 1},
		"no file": {"", "no file to check", 1},
	} {
		var report bytes.Buffer
		if code := start(strings.NewReader(test.files), &report); code != test.code || !strings.Contains(report.String(), test.report) || (test.report == "") != (report.Len() == 0) {
			t.Errorf("%s: exit code %d, report %q", name, code, &report)
		}
	}
}

// A wrong list of files must not look like a good result.
func TestNoFile(t *testing.T) {
	t.Parallel()
	for names, want := range map[string]string{
		"": "no file to check",
		"testdata/no-sql.txt\ntestdata/absent.txt\ntestdata/no-sql.txt\n": "testdata/absent.txt",
	} {
		if _, err := check(strings.NewReader(names), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("the list %q gave the error %v, want %s", names, err, want)
		}
	}
}
