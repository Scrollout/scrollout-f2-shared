package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGoExamples measures the examples with both commands and the recorder. The numbers of expected.tsv come from the rules, by hand.
func TestGoExamples(t *testing.T) {
	t.Parallel()
	folder := copyOfExamples(t, "go")
	// An example has no go.mod, because Go leaves a folder with this file out of a published module.
	write(t, folder, "go.mod", "module example.org/examples\n\ngo 1.27\n")
	rule := "files:\n  - { pattern: go.mod, kind: none, reason: \"File of the test\" }\n"
	write(t, folder, "crap.yaml", strings.Replace(contentOf(t, folder, "crap.yaml"), "files:\n", rule, 1))
	recorder, err := filepath.Abs(filepath.Join("recorder", "recorder.go"))
	if err != nil {
		t.Fatal(err)
	}
	wantResult(t, instrumentAll(t, folder, "--recorder", "go="+recorder), 0)

	tree, program := filepath.Join(folder, out, "tree"), filepath.Join(t.TempDir(), "examples")
	runProgram(t, folder, tree, "go", "build", "-o", program, ".")
	runProgram(t, folder, tree, program)
	write(t, folder, out+"/passed/examples", "")
	wantTable(t, folder, startReport(folder))
}

// copyOfExamples copies the examples of one language, except the refused ones.
func copyOfExamples(t *testing.T, language string) string {
	t.Helper()
	folder := t.TempDir()
	if err := os.CopyFS(folder, os.DirFS(filepath.Join("testdata", language))); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(folder, "refused")); err != nil {
		t.Fatal(err)
	}
	return folder
}

// runProgram runs one program in the changed copy. Its recorder writes to the folder of the measurement.
func runProgram(t *testing.T, folder, tree, name string, arguments ...string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), name, arguments...) //nolint:gosec // G204: the test names the program.
	command.Dir = tree
	command.Env = append(os.Environ(), "CRAP_PATHS="+filepath.Join(folder, out, "paths"))
	if text, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", command, err, text)
	}
}

// wantTable compares the complete table with the expected one. The examples have modules above the limit, so the check fails.
func wantTable(t *testing.T, folder string, got result) {
	t.Helper()
	wantResult(t, got, 1)
	want := strings.Split(contentOf(t, folder, "expected.tsv"), "\n")
	table := strings.Split(contentOf(t, folder, out, "report.tsv"), "\n")
	for index := range max(len(want), len(table)) {
		if lineOf(table, index) != lineOf(want, index) {
			t.Errorf("line %d: got %q, want %q", index+1, lineOf(table, index), lineOf(want, index))
		}
	}
	if t.Failed() {
		t.Log(got.output)
	}
}

func lineOf(lines []string, index int) string {
	if index < len(lines) {
		return lines[index]
	}
	return "no line"
}
