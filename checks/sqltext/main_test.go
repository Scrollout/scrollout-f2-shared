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
	for _, line := range strings.Split(strings.TrimSpace(withSQL), "\n") {
		if len(find(line)) == 0 {
			t.Errorf("no SQL found: %s", line)
		}
	}
}

func TestNoLineHasSQL(t *testing.T) {
	t.Parallel()
	for _, line := range strings.Split(strings.TrimSpace(withoutSQL), "\n") {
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

// A wrong list of files must not look like a good result.
func TestNoFile(t *testing.T) {
	t.Parallel()
	for _, names := range []string{"", "testdata/absent.txt\n"} {
		if _, err := check(strings.NewReader(names), &bytes.Buffer{}); err == nil {
			t.Errorf("no error for the list %q", names)
		}
	}
}
