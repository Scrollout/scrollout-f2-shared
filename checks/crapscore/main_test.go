package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

const (
	out = ".cache/crap"
	// goFile has a function with the complexity 6.
	goFile = `package main

func main() { choose(true, false, true, false, true) }

func choose(a, b, c, d, e bool) bool { return a && b && c && d && e || a }
`
	shellFile = "#!/bin/sh\nif a; then b; fi\n"
	settings  = `files:
  - { pattern: "**/*.go", kind: go }
  - { pattern: "**/*.sh", kind: shell }
  - { pattern: "**", kind: none, reason: "Text" }
groups:
  - { name: go, counts: true }
`
	// modules is the result of an earlier "instrument" for the tests of "report".
	modules = `[
{"number":1,"file":"a.go","name":"F","line":3,"language":"go","complexity":2,"outcomes":[{"decision":1,"name":"true"},{"decision":1,"name":"false"}],"measured":true},
{"number":2,"file":"a.sh","name":"<main>","line":1,"language":"shell","complexity":1,"outcomes":[],"measured":false}
]
`
)

// repository is a temporary folder with own files. The key is the path of a file.
type repository map[string]string

// example gives a correct repository with Go and shell code.
func example() repository {
	return repository{
		"crap.yaml": settings, "go.mod": "module example.org/a\n\ngo 1.27\n", "main.go": goFile, "tools/a.sh": shellFile, "docs/a.md": "# A\n",
		"recorder.txt": "package craprecorder\n",
	}
}

func (r repository) write(t *testing.T) string {
	t.Helper()
	folder := t.TempDir()
	for file, content := range r {
		write(t, folder, file, content)
	}
	return folder
}

func write(t *testing.T, folder, file, content string) {
	t.Helper()
	place := filepath.Join(folder, file)
	if err := os.MkdirAll(filepath.Dir(place), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(place, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func contentOf(t *testing.T, parts ...string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(parts...)) //nolint:gosec // G304: the test names the file.
	if err != nil {
		t.Error(err)
	}
	return string(content)
}

func exists(parts ...string) bool {
	_, err := os.Stat(filepath.Join(parts...))
	return err == nil
}

// result is what a command gives to its caller.
type result struct {
	code           int
	output, faults string
}

func start(folder, input string, arguments ...string) result {
	output, faults := &bytes.Buffer{}, &bytes.Buffer{}
	code := run(arguments, surroundings{folder: folder, input: strings.NewReader(input), output: output, faults: faults})
	return result{code, output.String(), faults.String()}
}

// instrumentAll gives each file of the folder to "instrument", except the ones of an earlier measurement.
func instrumentAll(t *testing.T, folder string, arguments ...string) result {
	t.Helper()
	var files strings.Builder
	err := fs.WalkDir(os.DirFS(folder), ".", func(file string, entry fs.DirEntry, err error) error {
		if entry.IsDir() && file == ".cache" {
			return fs.SkipDir
		}
		if !entry.IsDir() {
			_, _ = files.WriteString(file + "\n")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return start(folder, files.String(), slices.Concat([]string{"instrument", "--config", "crap.yaml", "--out", out}, arguments)...)
}

func modulesOf(t *testing.T, folder string) []source.Module {
	t.Helper()
	found, err := source.ReadModules(strings.NewReader(contentOf(t, folder, out, "modules.json")))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func wantResult(t *testing.T, got result, code int, faults ...string) {
	t.Helper()
	if got.code != code {
		t.Errorf("got the exit code %d, want %d", got.code, code)
	}
	for _, fault := range faults {
		if !strings.Contains(got.faults, fault) {
			t.Errorf("got the faults %q, want %q", got.faults, fault)
		}
	}
	if len(faults) == 0 && got.faults != "" {
		t.Errorf("got the faults %q", got.faults)
	}
}

func wantContent(t *testing.T, want string, parts ...string) {
	t.Helper()
	if got := contentOf(t, parts...); got != want {
		t.Errorf("%s: got the content %q, want %q", filepath.Join(parts...), got, want)
	}
}

func wantEmptyFolder(t *testing.T, parts ...string) {
	t.Helper()
	folder := filepath.Join(parts...)
	if entries, err := os.ReadDir(folder); err != nil || len(entries) > 0 {
		t.Errorf("the folder %s is not an empty one: %v, %v", folder, entries, err)
	}
}

func TestWrongArguments(t *testing.T) {
	t.Parallel()
	folder := example().write(t)
	for arguments, want := range map[string]string{
		"":                                      "no command",
		"measure":                               `unknown command "measure"`,
		"instrument":                            "instrument needs --config",
		"instrument --config crap.yaml":         "instrument needs --out",
		"report --in " + out:                    "report needs --config",
		"report --config crap.yaml":             "report needs --in",
		"report --config crap.yaml --in a --b":  "-b",
		"report --config crap.yaml --in a more": `unexpected argument "more"`,
		"instrument --config crap.yaml --out a --recorder go":           `wrong recorder "go", use <language>=<file>`,
		"instrument --config crap.yaml --out a --recorder go=":          `wrong recorder "go=", use <language>=<file>`,
		"instrument --config crap.yaml --out a --recorder shell=a.sh":   `wrong recorder "shell=a.sh", use <language>=<file>`,
		"instrument --config crap.yaml --out a --recorder ruby=main.go": `wrong recorder "ruby=main.go", use <language>=<file>`,
	} {
		got := start(folder, "", strings.Fields(arguments)...)
		wantResult(t, got, 2, want, "usage: crapscore instrument --config ")
		if got.output != "" {
			t.Errorf("%q wrote %q", arguments, got.output)
		}
	}
	if exists(folder, "a") {
		t.Error("a wrong call wrote a file")
	}
}

func TestWrongSettings(t *testing.T) {
	t.Parallel()
	folder := repository{"wrong.yaml": "files: [{ pattern: a, kind: ruby }, { pattern: b, kind: none }]\n"}.write(t)
	faults := []string{`wrong.yaml: pattern "a": unknown kind "ruby"` + "\n", `wrong.yaml: pattern "b": the kind none needs a reason` + "\n"}
	wantResult(t, start(folder, "a\n", "instrument", "--config", "wrong.yaml", "--out", out), 2, faults...)
	wantResult(t, start(folder, "", "report", "--config", "wrong.yaml", "--in", out), 2, faults...)
	wantResult(t, start(folder, "a\n", "instrument", "--config", "absent.yaml", "--out", out), 2, "absent.yaml: ")
	wantResult(t, start(folder, "", "report", "--config", "absent.yaml", "--in", out), 2, "absent.yaml: ")
}

func TestInstrument(t *testing.T) {
	t.Parallel()
	folder := example().write(t)
	got := instrumentAll(t, folder, "--recorder", "go=recorder.txt")
	wantResult(t, got, 0)
	if got.output != "" {
		t.Errorf("got the output %q", got.output)
	}
	type short struct {
		number     source.Number
		place      string
		complexity source.Complexity
		isMeasured bool
	}
	var found []short
	for _, module := range modulesOf(t, folder) {
		found = append(found, short{module.Number, module.File + " " + module.Name, module.Complexity, module.Measured})
	}
	want := []short{{1, "main.go main", 1, true}, {2, "main.go choose", 6, true}, {3, "tools/a.sh <main>", 2, false}}
	if !slices.Equal(found, want) {
		t.Errorf("got the modules %v, want %v", found, want)
	}
	for _, name := range []string{"paths", "passed"} {
		wantEmptyFolder(t, folder, out, name)
	}
}

// The copy has each file. Only the files of a measured language change, and the original never does.
func TestCopyOfTheRepository(t *testing.T) {
	t.Parallel()
	// permission is the one of a program.
	const permission = 0o700
	files := example()
	folder := files.write(t)
	if err := os.Chmod(filepath.Join(folder, "tools", "a.sh"), permission); err != nil { //nolint:gosec // G302: the test needs a program.
		t.Fatal(err)
	}
	wantResult(t, instrumentAll(t, folder, "--recorder", "go=recorder.txt"), 0)
	tree := filepath.Join(folder, out, "tree")
	for file, content := range files {
		wantContent(t, content, folder, file)
		if isEqual := contentOf(t, tree, file) == content; isEqual == (file == "main.go") {
			t.Errorf("%s in the copy: equal to the original is %t", file, isEqual)
		}
	}
	if !strings.Contains(contentOf(t, tree, "main.go"), `"example.org/a/craprecorder"`) {
		t.Error("the changed file does not import the recorder")
	}
	wantContent(t, files["recorder.txt"], tree, "craprecorder", "recorder.txt")
	wantPermission(t, permission, tree, "tools", "a.sh")
}

func wantPermission(t *testing.T, want fs.FileMode, parts ...string) {
	t.Helper()
	file := filepath.Join(parts...)
	if entry, err := os.Stat(file); err != nil || entry.Mode().Perm() != want {
		t.Errorf("%s: got %v, error %v, want the permission %v", file, entry, err, want)
	}
}

// Each Go module of the copy gets the recorder, so no go.mod changes.
func TestRecorderOfSeveralGoModules(t *testing.T) {
	t.Parallel()
	files := example()
	files["checks/go.mod"] = "// The checks.\nmodule example.org/a/more // Its own module.\n"
	files["checks/deep/a.go"] = "package deep\n\nfunc F() {}\n"
	folder := files.write(t)
	wantResult(t, instrumentAll(t, folder, "--recorder", "go=recorder.txt"), 0)
	tree := filepath.Join(folder, out, "tree")
	if !strings.Contains(contentOf(t, tree, "checks", "deep", "a.go"), `"example.org/a/more/craprecorder"`) {
		t.Error("the file does not import the recorder of its module")
	}
	if !exists(tree, "checks", "craprecorder", "recorder.txt") || !exists(tree, "craprecorder", "recorder.txt") {
		t.Error("a module has no recorder")
	}
}

// A recorder cannot record itself.
func TestRecorderInTheList(t *testing.T) {
	t.Parallel()
	files := example()
	files["tools/recorder.go"] = "package recorder\n\nfunc Enter() {}\n"
	files["tools/recorder.py"] = "def enter():\n    pass\n"
	files["tools/more.py"] = "def more():\n    pass\n"
	files["crap.yaml"] = "files:\n  - { pattern: \"**/*.py\", kind: python }\n" + strings.TrimPrefix(settings, "files:\n")
	folder := files.write(t)
	got := instrumentAll(t, folder, "--recorder", "go=tools/recorder.go", "--recorder", "python=tools/recorder.py", "--recorder", "python=tools/more.py")
	wantResult(t, got, 0)
	for _, file := range []string{"tools/recorder.go", "tools/recorder.py", "tools/more.py"} {
		wantContent(t, files[file], folder, out, "tree", file)
	}
	for _, name := range []string{"recorder.py", "more.py"} {
		wantContent(t, files["tools/"+name], folder, out, "recorder", name)
	}
	if measured, want := measuredFiles(t, folder), []string{"main.go", "main.go"}; !slices.Equal(measured, want) {
		t.Errorf("measured: got %q, want %q", measured, want)
	}
}

// measuredFiles gives the file of each measured module.
func measuredFiles(t *testing.T, folder string) []string {
	t.Helper()
	var files []string
	for _, module := range modulesOf(t, folder) {
		if module.Measured {
			files = append(files, module.File)
		}
	}
	return files
}

func TestMissingRecorder(t *testing.T) {
	t.Parallel()
	folder := example().write(t)
	wantResult(t, instrumentAll(t, folder), 2, "the language go has files, but no --recorder")
	wantResult(t, instrumentAll(t, folder, "--recorder", "lua=recorder.txt"), 2, "the language go has files, but no --recorder")
	folder = repository{
		"crap.yaml": "files:\n  - { pattern: a.ts, kind: typescript }\n  - { pattern: \"*\", kind: none, reason: Text }\n",
		"a.ts":      "let a = 1;\n", "recorder.js.txt": "",
	}.write(t)
	wantResult(t, instrumentAll(t, folder, "--recorder", "javascript=recorder.js.txt"), 2, "the language typescript has files, but no --recorder")
	wantResult(t, instrumentAll(t, folder, "--recorder", "typescript=recorder.js.txt"), 0)
	if got := instrumentAll(t, folder, "--recorder", "typescript=absent.js"); got.code == 0 || !strings.Contains(got.faults, "absent.js") {
		t.Errorf("a recorder that does not exist: %+v", got)
	}
}

func TestScriptsOfAYAMLFile(t *testing.T) {
	t.Parallel()
	folder := repository{
		"crap.yaml":  "files:\n  - { pattern: jobs/a.yml, kind: yaml }\n  - { pattern: crap.yaml, kind: none, reason: Text }\n",
		"jobs/a.yml": "run: a || b\n",
		// The scripts can be in the folder of the measurement. "instrument" does not delete them.
		out + "/scripts/jobs/a.yml/1.sh": "#!/bin/bash\nset -e\n# line: 7\na || b\n",
	}.write(t)
	wantResult(t, instrumentAll(t, folder), 2, "the kind yaml has files, but no --scripts")
	wantResult(t, instrumentAll(t, folder, "--scripts", out+"/scripts"), 0)
	found := modulesOf(t, folder)
	if len(found) != 1 || found[0].File != "jobs/a.yml" || found[0].Line != 7 || found[0].Name != "<script 1>" || found[0].Complexity != 2 {
		t.Errorf("got the modules %+v", found)
	}
}

// An old row must never count for new code.
func TestInstrumentDeletesTheEarlierRun(t *testing.T) {
	t.Parallel()
	folder := example().write(t)
	old := []string{"tree/old.go", "paths/old.tsv", "passed/go", "recorder/old.py", "report.tsv"}
	for _, file := range append(old, "modules.json", "mine/a.txt") {
		write(t, folder, filepath.Join(out, file), "old")
	}
	wantResult(t, instrumentAll(t, folder, "--recorder", "go=recorder.txt"), 0)
	for _, file := range old {
		if exists(folder, out, file) {
			t.Errorf("%s still exists", file)
		}
	}
	if !exists(folder, out, "mine/a.txt") {
		t.Error("a file of somebody else is gone")
	}
	if len(modulesOf(t, folder)) != 3 {
		t.Error("the list of the modules is the old one")
	}
}

// A run with a failure names each wrong file. No earlier measurement stays, because a report could use it.
func TestInstrumentGivesAllFailures(t *testing.T) {
	t.Parallel()
	files := example()
	files["crap.yaml"] = `files:
  - { pattern: "**/*.go", kind: go }
  - { pattern: "**/*.sh", kind: shell }
  - { pattern: "**/*.lua", kind: lua }
  - { pattern: "*.*", kind: none, reason: "Text" }
  - { pattern: "docs/*", kind: none, reason: "Text" }
`
	files["wrong.go"] = "package main\n\nfunc {\n"
	files["tools/b.sh"] = "a\nselect b in c; do d; done\nif a -a; then [ a -a b ]; fi\n"
	files["bin/trial.rb"] = "puts 1\n"
	files["docs/tool"] = "#!/usr/bin/ruby\n"
	folder := files.write(t)
	write(t, folder, out+"/modules.json", modules)
	write(t, folder, out+"/passed/go", "")
	got := instrumentAll(t, folder, "--recorder", "go=recorder.txt")
	wantResult(t, got, 1,
		"bin/trial.rb: no pattern gives this file a kind\n",
		"docs/tool: the kind is none, but the first line names an interpreter: #!/usr/bin/ruby\n",
		"pattern \"**/*.lua\" matches no file\n",
		"wrong.go:3: syntax fault\n",
		"tools/b.sh:2: select has no rule\n",
		"tools/b.sh:3: -a inside [ ]\n")
	for _, file := range []string{"modules.json", "tree", "passed/go"} {
		if exists(folder, out, file) {
			t.Errorf("%s exists after a failure", file)
		}
	}
}

func TestInstrumentRefusesTheList(t *testing.T) {
	t.Parallel()
	folder := example().write(t)
	for input, want := range map[string]string{
		"":                               "no file to check",
		"\n\n":                           "no file to check",
		"main.go\ntools/a.sh\nabsent.go": "absent.go: ",
		"main.go\ntools/a.sh\n../a.go\n": "../a.go: ",
		"main.go\ntools/a.sh\na.md\n":    "main.go: no go.mod above this file",
	} {
		write(t, folder, "a.md", "text")
		got := start(folder, input, "instrument", "--config", "crap.yaml", "--out", out, "--recorder", "go=recorder.txt")
		wantResult(t, got, 1, want)
		if exists(folder, out, "modules.json") {
			t.Errorf("%q: a list of modules exists after a failure", input)
		}
	}
}

// measurement gives a repository after its tests. Each group passed, and module 1 has two paths.
func measurement() repository {
	return repository{
		"crap.yaml": settings, "a.go": "", "a.sh": "", out + "/modules.json": modules, out + "/passed/go": "",
		out + "/paths/a.tsv": "1\t1\t1\t0\n", out + "/paths/b.tsv": "1\t1\t0\t1\n1\t1\t1\t0\n",
	}
}

func startReport(folder string, arguments ...string) result {
	return start(folder, "", slices.Concat([]string{"report", "--config", "crap.yaml", "--in", out}, arguments)...)
}

func TestReport(t *testing.T) {
	t.Parallel()
	folder := measurement().write(t)
	got := startReport(folder)
	wantResult(t, got, 0)
	want := `== crap: scores
Count for the coverage: go
Do not count: none
2 modules, 0 above the limit, 0 deviations. All modules: .cache/crap/report.tsv
`
	if got.output != want {
		t.Errorf("got\n%swant\n%s", got.output, want)
	}
	table := "2.00\t2\t2\t1.00\ta.go:3\tF\twithin\n2.00\t1\t0\tnot measured\ta.sh:1\t<main>\twithin\n"
	if got := contentOf(t, folder, out, "report.tsv"); got != table {
		t.Errorf("got\n%swant\n%s", got, table)
	}
}

// Only the option permits a module above the limit, and only such a module.
func TestReportOnly(t *testing.T) {
	t.Parallel()
	files := measurement()
	files[out+"/modules.json"] = `[{"number":1,"file":"a.sh","name":"f","line":1,"language":"shell","complexity":6,"outcomes":[` +
		strings.TrimSuffix(strings.Repeat(`{"decision":1,"name":"one"},`, 6), ",") + `],"measured":false}]`
	delete(files, out+"/paths/a.tsv")
	delete(files, out+"/paths/b.tsv")
	folder := files.write(t)
	const line = "a.sh:1 f: score 42.00, complexity 6, coverage not measured. A split is necessary.\n"
	for code, arguments := range [][]string{{"--report-only"}, nil} {
		wantReport(t, startReport(folder, arguments...), code, line)
	}
	write(t, folder, "crap.yaml", settings+"deviations:\n  - { file: a.sh, name: gone, rule: XXXI, circumstances: a, reason: b, precautions: c, "+
		"locations: [a.sh, b.sh, ../"+filepath.Base(folder)+"/a.sh] }\n")
	got := startReport(folder, "--report-only")
	for _, want := range []string{"no module has this file and name\n", "the location b.sh does not exist\n", "/a.sh does not exist\n"} {
		wantReport(t, got, 1, want)
	}
}

// wantReport looks for one text in the output of "report".
func wantReport(t *testing.T, got result, code int, text string) {
	t.Helper()
	if got.code != code || !strings.Contains(got.output, text) {
		t.Errorf("want the exit code %d and %q, got %+v", code, text, got)
	}
}

// If the measurement is not complete, no score is reported, also not the one of an earlier run.
func TestReportOfAnIncompleteMeasurement(t *testing.T) {
	t.Parallel()
	for want, change := range map[string]func(repository){
		"test group go: it failed or did not end\n":                      func(r repository) { delete(r, out+"/passed/go") },
		"paths/b.tsv:2: unknown module 7\n":                              func(r repository) { r[out+"/paths/b.tsv"] = "1\t1\t0\t1\n7\t1\n" },
		"paths/b.tsv:1: module 1 needs 3 columns, this row has 1\n":      func(r repository) { r[out+"/paths/b.tsv"] = "1\t1\n" },
		"module 1: 3 independent paths are more than the complexity 2\n": func(r repository) { r[out+"/paths/c.tsv"] = "1\t1\t0\t0\n" },
	} {
		files := measurement()
		files[out+"/report.tsv"] = "old"
		change(files)
		folder := files.write(t)
		got := startReport(folder, "--report-only")
		if got.code != 1 || !strings.Contains(got.output, want) || !strings.Contains(got.output, "No score is reported") {
			t.Errorf("want the exit code 1 and %q, got %+v", want, got)
		}
		if exists(folder, out, "report.tsv") {
			t.Error("a table exists")
		}
	}
}

func TestReportWithoutAMeasurement(t *testing.T) {
	t.Parallel()
	files := measurement()
	delete(files, out+"/modules.json")
	files[out+"/report.tsv"] = "old"
	folder := files.write(t)
	wantResult(t, startReport(folder), 1, "modules.json does not exist, start instrument first")
	if exists(folder, out, "report.tsv") {
		t.Error("the table of an earlier run still exists")
	}
	write(t, folder, out+"/modules.json", "[{")
	wantResult(t, startReport(folder), 1, "modules.json: ")
}

// Both commands work together: without a test, the function with the complexity 6 needs one more path.
func TestBothCommands(t *testing.T) {
	t.Parallel()
	folder := example().write(t)
	wantResult(t, instrumentAll(t, folder, "--recorder", "go=recorder.txt"), 0)
	write(t, folder, out+"/passed/go", "")
	const line = "main.go:5 choose: score 42.00, complexity 6, tested paths 0. One more independent path is necessary."
	if got := startReport(folder); got.code != 1 || !strings.Contains(got.output, line) {
		t.Errorf("without a path: got %+v", got)
	}
	found := modulesOf(t, folder)
	if len(found) != 3 {
		t.Fatalf("got the modules %+v", found)
	}
	write(t, folder, out+"/paths/a.tsv", "2\t1"+strings.Repeat("\t0", found[1].Columns()-1)+"\n")
	if got := startReport(folder); got.code != 0 || !strings.Contains(got.output, "3 modules, 0 above the limit, 0 deviations.") {
		t.Errorf("with a path: got %+v", got)
	}
}
