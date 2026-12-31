package config_test

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/config"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

const correct = `files:
  - { pattern: "**/testdata/**", kind: none, reason: "Input of tests" }
  - { pattern: "**/*.go", kind: go }
groups:
  - { name: go-api, counts: true }
  - { name: acceptance, counts: false, reason: "Needs the complete system" }
deviations:
  - file: example/worker.go
    name: Worker.Round
    rule: XXXI
    circumstances: "One"
    reason: "Two"
    precautions: "Three"
    locations: ["example/worker.go", "example/other.go"]
`

func TestRead(t *testing.T) {
	t.Parallel()
	want := config.Config{
		Files: []config.Rule{
			{Pattern: "**/testdata/**", Kind: source.KindNone, Reason: "Input of tests"},
			{Pattern: "**/*.go", Kind: source.KindGo},
		},
		Groups: []config.Group{
			{Name: "go-api", Counts: true},
			{Name: "acceptance", Reason: "Needs the complete system"},
		},
		Deviations: []config.Deviation{{
			File: "example/worker.go", Name: "Worker.Round", Rule: "XXXI", Circumstances: "One", Reason: "Two", Precautions: "Three",
			Locations: []string{"example/worker.go", "example/other.go"},
		}},
	}
	got, err := config.Read([]byte(correct))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("error %v, got %+v, want %+v", err, got, want)
	}
}

// The report names each empty detail of a deviation. So it is no fault here.
func TestReadKeepsAnEmptyDetail(t *testing.T) {
	t.Parallel()
	got, err := config.Read([]byte("deviations:\n  - { file: a.go, name: F }\n"))
	want := []config.Deviation{{File: "a.go", Name: "F"}}
	if err != nil || !reflect.DeepEqual(got.Deviations, want) {
		t.Errorf("error %v, got %+v, want %+v", err, got.Deviations, want)
	}
}

func TestReadKnowsEachKind(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"go", "python", "typescript", "javascript", "lua", "shell", "sql", "make", "docker", "yaml", "none"} {
		got, err := config.Read([]byte("files: [{ pattern: a, kind: " + kind + ", reason: b }]"))
		want := []config.Rule{{Pattern: "a", Kind: source.Kind(kind), Reason: "b"}}
		if err != nil || !reflect.DeepEqual(got.Files, want) {
			t.Errorf("%s: error %v, got %+v", kind, err, got.Files)
		}
	}
}

func TestReadRefuses(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ content, want string }{
		"no YAML":                         {"files: [", "line 1"},
		"unknown field":                   {"files:\n  - { pattern: a, kind: go, colour: red }\n", "colour"},
		"line of an unknown field":        {"files:\n  - { pattern: a, kind: go, colour: red }\n", "line 2"},
		"unknown field at the top":        {"limit: 40\n", "limit"},
		"unknown field of a group":        {"groups: [{ name: a, count: true }]", "count"},
		"unknown field of a deviation":    {"deviations: [{ file: a.go, limit: 40 }]", "limit"},
		"wrong type":                      {"groups: [{ name: a, counts: perhaps }]", "perhaps"},
		"second document":                 {correct + "---\nfiles: []\n", "more than one YAML document"},
		"wrong pattern":                   {`files: [{ pattern: "a/[", kind: go }]`, `pattern "a/[": wrong pattern`},
		"empty pattern":                   {`files: [{ kind: go }]`, `pattern "": wrong pattern`},
		"unknown kind":                    {`files: [{ pattern: "**/*.rb", kind: ruby }]`, `pattern "**/*.rb": unknown kind "ruby"`},
		"no kind":                         {`files: [{ pattern: "**/*.rb" }]`, `pattern "**/*.rb": unknown kind ""`},
		"none without a reason":           {`files: [{ pattern: "**/*.md", kind: none }]`, `pattern "**/*.md": the kind none needs a reason`},
		"none with spaces as reason":      {`files: [{ pattern: "**/*.md", kind: none, reason: " " }]`, `pattern "**/*.md": the kind none needs a reason`},
		"group without a name":            {"groups: [{ counts: true }]", `group "": wrong name`},
		"group with a folder in its name": {"groups: [{ name: ../a, counts: true }]", `group "../a": wrong name`},
		"group with the name of a folder": {"groups: [{ name: .., counts: true }]", `group "..": wrong name`},
	} {
		if _, err := config.Read([]byte(test.content)); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got the error %v, want %s", name, err, test.want)
		}
	}
}

func TestReadGivesAllFaults(t *testing.T) {
	t.Parallel()
	_, err := config.Read([]byte(`files:
  - { pattern: "**/*.rb", kind: ruby }
  - { pattern: "**/*.go", kind: go }
  - { pattern: "**/*.md", kind: none }
groups:
  - { name: a/b, counts: true }
`))
	wantFaults(t, err, `pattern "**/*.rb": unknown kind "ruby"`, `pattern "**/*.md": the kind none needs a reason`, `group "a/b": wrong name`)
}

// The first pattern that matches gives the kind.
func TestAssign(t *testing.T) {
	t.Parallel()
	read, err := config.Read([]byte(`files:
  - { pattern: "**/testdata/**", kind: none, reason: "Input of tests" }
  - { pattern: "**/*_test.go", kind: go }
  - { pattern: "tools/*.sh", kind: shell }
  - { pattern: "**/*.go", kind: go }
  - { pattern: "Makefile", kind: make }
  - { pattern: "**/Dockerfile*", kind: docker }
  - { pattern: "**/*.[jt]s", kind: typescript }
  - { pattern: "**", kind: none, reason: "Text" }
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []config.File{
		{Path: "b.go", Kind: source.KindGo},
		{Path: "a/b/c.go", Kind: source.KindGo},
		{Path: "a/c_test.go", Kind: source.KindGo},
		{Path: "a/testdata/b/c.go", Kind: source.KindNone},
		{Path: "testdata/c.go", Kind: source.KindNone},
		{Path: "tools/a.sh", Kind: source.KindShell},
		{Path: "tools/more/a.sh", Kind: source.KindNone},
		{Path: "Makefile", Kind: source.KindMake},
		{Path: "a/Makefile", Kind: source.KindNone},
		{Path: "a/Dockerfile.go", Kind: source.KindGo},
		{Path: "a/Dockerfile", Kind: source.KindDocker},
		{Path: ".github/a.js", Kind: source.KindTypeScript},
		{Path: "a/.hidden", Kind: source.KindNone},
	}
	repository := fstest.MapFS{}
	var paths []string
	for _, file := range want {
		repository[file.Path] = &fstest.MapFile{Data: []byte("text\n")}
		paths = append(paths, file.Path)
	}
	got, err := read.Assign(repository, paths)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("error %v\ngot  %v\nwant %v", err, got, want)
	}
}

func TestAssignRefusesAFileWithoutAKind(t *testing.T) {
	t.Parallel()
	settings := config.Config{Files: []config.Rule{{Pattern: "**/*.go", Kind: source.KindGo}}}
	_, err := settings.Assign(fstest.MapFS{}, []string{"trial.rb", "a.go", "a/b.rb"})
	wantFaults(t, err, "trial.rb: no pattern gives this file a kind", "a/b.rb: no pattern gives this file a kind")
}

func TestAssignRefusesAPatternWithoutAFile(t *testing.T) {
	t.Parallel()
	settings := config.Config{Files: []config.Rule{
		{Pattern: "**/*.go", Kind: source.KindGo},
		{Pattern: "**/*.rb", Kind: source.KindShell},
		{Pattern: "a.go", Kind: source.KindGo},
		{Pattern: "*/a.go", Kind: source.KindGo},
	}}
	// The first pattern takes a.go, but the third one still matches it.
	_, err := settings.Assign(fstest.MapFS{}, []string{"a.go"})
	wantFaults(t, err, `pattern "**/*.rb" matches no file`, `pattern "*/a.go" matches no file`)
}

func TestAssignRefusesAProgramWithTheKindNone(t *testing.T) {
	t.Parallel()
	settings := config.Config{Files: []config.Rule{
		{Pattern: "*.sh", Kind: source.KindShell},
		{Pattern: "**", Kind: source.KindNone, Reason: "Text"},
	}}
	repository := fstest.MapFS{
		"tool":       {Data: []byte("#!/usr/bin/env python3\nprint(1)\n")},
		"spaces":     {Data: []byte("#! /bin/sh")},
		"a.sh":       {Data: []byte("#!/bin/sh\n")},
		"second.txt": {Data: []byte("text\n#!/bin/sh\n")},
		"lint.txt":   {Data: []byte("#![allow(unused)]\n")},
		"empty":      {},
	}
	_, err := settings.Assign(repository, []string{"tool", "spaces", "a.sh", "second.txt", "lint.txt", "empty", "absent"})
	wantFaults(t, err,
		"tool: the kind is none, but the first line names an interpreter: #!/usr/bin/env python3",
		"spaces: the kind is none, but the first line names an interpreter: #! /bin/sh",
		"absent: ")
}

func TestAssignRefusesNoRepository(t *testing.T) {
	t.Parallel()
	if _, err := (config.Config{}).Assign(nil, nil); err == nil || !strings.Contains(err.Error(), "parameter repository: ") {
		t.Errorf("got the error %v", err)
	}
}

// wantFaults compares each line of an error with the start of the expected one.
func wantFaults(t *testing.T, err error, want ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want %q", want)
	}
	got := strings.Split(err.Error(), "\n")
	if len(got) != len(want) {
		t.Fatalf("got %d faults, want %d: %q", len(got), len(want), got)
	}
	for index, line := range got {
		if !strings.HasPrefix(line, want[index]) {
			t.Errorf("got the fault %q, want %q", line, want[index])
		}
	}
}
