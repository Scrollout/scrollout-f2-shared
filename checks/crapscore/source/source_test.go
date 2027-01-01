package source_test

import (
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

const (
	examples = "../testdata"
	// scripts is the folder with the shell scripts of the YAML files of an example.
	scripts = "scripts"
	refused = "refused"
	results = "expected.tsv"
)

// kindOf gives the kind of a file of the examples. The settings and the expected results have the kind none.
func kindOf(t testing.TB, file string) source.Kind {
	t.Helper()
	kinds := map[string]source.Kind{
		"crap.yaml": source.KindNone, results: source.KindNone, "Makefile": source.KindMake, "Dockerfile": source.KindDocker,
		".go": source.KindGo, ".py": source.KindPython, ".ts": source.KindTypeScript, ".js": source.KindJavaScript, ".lua": source.KindLua,
		".sh": source.KindShell, ".sql": source.KindSQL, ".yaml": source.KindYAML,
	}
	if kind, isKnown := kinds[path.Base(file)]; isKnown {
		return kind
	}
	kind, isKnown := kinds[path.Ext(file)]
	if !isKnown {
		t.Fatalf("no kind for the example %s", file)
	}
	return kind
}

// filesIn gives each file of an example that a reader can read. The refused files are only in their own folder.
func filesIn(t testing.TB, folder string) []string {
	t.Helper()
	var all []string
	err := fs.WalkDir(os.DirFS(folder), ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && slices.Contains([]string{scripts, refused}, file) {
			return fs.SkipDir
		}
		if !entry.IsDir() && kindOf(t, file) != source.KindNone {
			all = append(all, file)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatalf("the folder %s has no example", folder)
	}
	return all
}

func contentOf(t testing.TB, parts ...string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(parts...)) //nolint:gosec // G304: the test names the file.
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func readExample(t testing.TB, folder, file string, first source.Number) (source.Input, source.Output) {
	t.Helper()
	input := source.Input{Path: file, Content: contentOf(t, folder, file), First: first, Recorder: "example"}
	if kindOf(t, file) == source.KindYAML {
		found, err := source.ReadScripts(os.DirFS(filepath.Join(folder, scripts)), file)
		if err != nil {
			t.Fatal(err)
		}
		input.Scripts = found
	}
	output, err := source.Read(kindOf(t, file), input)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return input, output
}

func compare(t *testing.T, got, want []string) {
	t.Helper()
	for _, line := range got {
		if !slices.Contains(want, line) {
			t.Errorf("not expected: %s", line)
		}
	}
	for _, line := range want {
		if !slices.Contains(got, line) {
			t.Errorf("missing: %s", line)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d lines, want %d", len(got), len(want))
	}
}

func linesOf(t *testing.T, parts ...string) []string {
	t.Helper()
	text := strings.TrimSpace(string(contentOf(t, parts...)))
	if text == "" {
		t.Fatalf("%s is empty", filepath.Join(parts...))
	}
	return strings.Split(text, "\n")
}

// eachLanguage runs a test for the folder of each language, or only for the given ones. An absent folder is a fault.
func eachLanguage(t *testing.T, languages []string, test func(*testing.T, string)) {
	t.Helper()
	for _, language := range languages {
		_ = t.Run(language, func(t *testing.T) {
			t.Parallel()
			test(t, filepath.Join(examples, language))
		})
	}
}

func all() []string { return append(measured(), "shell", "sql") }

func measured() []string { return []string{"go", "python", "typescript", "javascript", "lua"} }

// The name, the place, and the complexity of each module are the ones that somebody found by hand.
func TestModules(t *testing.T) {
	t.Parallel()
	eachLanguage(t, all(), func(t *testing.T, folder string) {
		t.Helper()
		var got, want []string
		first := source.Number(1)
		for _, file := range filesIn(t, folder) {
			_, output := readExample(t, folder, file, first)
			for _, refusal := range output.Refused {
				t.Errorf("refused: %s", refusal)
			}
			for _, module := range output.Modules {
				got = append(got, fmt.Sprintf("%s:%d %s: complexity %d, measured %t", module.File, module.Line, module.Name, module.Complexity, module.Measured))
			}
			first += source.Number(len(output.Modules))
		}
		for _, line := range linesOf(t, folder, results) {
			columns := strings.Split(line, "\t")
			if len(columns) != 7 {
				t.Fatalf("%s has a line with %d columns: %q", results, len(columns), line)
			}
			want = append(want, fmt.Sprintf("%s %s: complexity %s, measured %t", columns[4], columns[5], columns[1], columns[3] != "not measured"))
		}
		compare(t, got, want)
	})
}

// The outcomes of each module agree with its complexity, and its numbers follow the first one.
func TestOutcomes(t *testing.T) {
	t.Parallel()
	eachLanguage(t, all(), func(t *testing.T, folder string) {
		t.Helper()
		const first = 40
		found := 0
		for _, file := range filesIn(t, folder) {
			input, output := readExample(t, folder, file, first)
			checkOutput(t, input, output)
			found += len(output.Modules)
		}
		if found == 0 {
			t.Error("no module found")
		}
	})
}

// checkOutput checks what is true for each result, also for the one of random text.
func checkOutput(t *testing.T, input source.Input, output source.Output) {
	t.Helper()
	names := map[string]bool{"": true}
	for index, module := range output.Modules {
		if names[module.Name] || module.File != input.Path || module.Line < 1 {
			t.Errorf("wrong file, line, or name, or a name that exists twice: %+v", module)
		}
		names[module.Name] = true
		if module.Number != input.First+source.Number(index) || module.Measured != module.Language.IsMeasured() {
			t.Errorf("wrong number, language, or measurement: %+v", module)
		}
		checkComplexity(t, module)
	}
	checkRefusals(t, input, output)
}

func checkRefusals(t *testing.T, input source.Input, output source.Output) {
	t.Helper()
	for _, refusal := range output.Refused {
		if refusal.File != input.Path || refusal.Line < 1 || refusal.Construct == "" {
			t.Errorf("incomplete refusal: %+v", refusal)
		}
	}
}

func checkComplexity(t *testing.T, module source.Module) {
	t.Helper()
	outcomes, decisions := len(module.Outcomes), decisionsOf(t, module)
	if module.Complexity < 1 || int(module.Complexity) != outcomes-decisions+1 {
		t.Errorf("%s: %d outcomes of %d decisions do not give the complexity %d", module.Name, outcomes, decisions, module.Complexity)
	}
	if module.Columns() != outcomes+1 {
		t.Errorf("%s: got %d columns, want %d", module.Name, module.Columns(), outcomes+1)
	}
}

// decisionsOf gives the number of decisions. They have the numbers 1, 2, 3, without a gap.
func decisionsOf(t *testing.T, module source.Module) int {
	t.Helper()
	last := 0
	for _, outcome := range module.Outcomes {
		if outcome.Decision != last && outcome.Decision != last+1 || outcome.Decision < 1 || outcome.Name == "" {
			t.Errorf("%s: wrong outcome %+v after the decision %d", module.Name, outcome, last)
		}
		last = outcome.Decision
	}
	return last
}

func TestRefusedConstructs(t *testing.T) {
	t.Parallel()
	eachLanguage(t, all(), func(t *testing.T, folder string) {
		t.Helper()
		folder = filepath.Join(folder, refused)
		var got []string
		for _, file := range filesIn(t, folder) {
			_, output := readExample(t, folder, file, 1)
			for _, refusal := range output.Refused {
				got = append(got, fmt.Sprintf("%s\t%d\t%s", refusal.File, refusal.Line, refusal.Construct))
			}
		}
		compare(t, got, linesOf(t, folder, results))
	})
}

func TestAllRefusedConstructsOfAFile(t *testing.T) {
	t.Parallel()
	content := `package a

var first = isSet && isSet

func F(number int) {
	switch number {
	case 1:
		fallthrough
	default:
	}
}

var second = isSet || isSet
`
	output, err := source.Read(source.KindGo, source.Input{Path: "a.go", Content: []byte(content), First: 1, Recorder: "example"})
	if err != nil {
		t.Fatal(err)
	}
	want := []source.Refusal{
		{File: "a.go", Line: 3, Construct: "decision in the initial value of a package variable"},
		{File: "a.go", Line: 8, Construct: "fallthrough has no rule"},
		{File: "a.go", Line: 13, Construct: "decision in the initial value of a package variable"},
	}
	if !reflect.DeepEqual(output.Refused, want) {
		t.Errorf("got %v, want %v", output.Refused, want)
	}
	if got := want[0].String(); got != "a.go:3: decision in the initial value of a package variable" {
		t.Errorf("got the text %q", got)
	}
}

// Messages of failed tests must name the correct line. So each line keeps its text, with more text between its characters.
func TestInsertedTextStaysOnItsLine(t *testing.T) {
	t.Parallel()
	eachLanguage(t, []string{"go", "typescript", "javascript", "lua"}, func(t *testing.T, folder string) {
		t.Helper()
		for _, file := range filesIn(t, folder) {
			input, output := readExample(t, folder, file, 1)
			before, after := strings.Split(string(input.Content), "\n"), strings.Split(string(output.Text), "\n")
			if len(before) != len(after) {
				t.Errorf("%s has %d lines after the change, and %d before", file, len(after), len(before))
				continue
			}
			for index, line := range before {
				if !isInside(line, after[index]) {
					t.Errorf("%s:%d lost a part of its text\nbefore %s\nafter  %s", file, index+1, line, after[index])
				}
			}
		}
	})
}

// isInside says that the longer text has all bytes of the shorter one, in the same order.
func isInside(shorter, longer string) bool {
	for index := range len(longer) {
		if shorter != "" && shorter[0] == longer[index] {
			shorter = shorter[1:]
		}
	}
	return shorter == ""
}

func TestChangedFileHasACorrectSyntax(t *testing.T) {
	t.Parallel()
	eachLanguage(t, measured(), func(t *testing.T, folder string) {
		t.Helper()
		for _, file := range filesIn(t, folder) {
			input, output := readExample(t, folder, file, 1)
			// Only a file without a module, e.g. one with types, stays as it is.
			if output.Text == nil || bytes.Equal(output.Text, input.Content) != (len(output.Modules) == 0) {
				t.Errorf("%s has %d modules, and the changed file is %q", file, len(output.Modules), output.Text)
			}
			input.Content = output.Text
			again, err := source.Read(kindOf(t, file), input)
			if err != nil {
				t.Fatal(err)
			}
			for _, refusal := range again.Refused {
				if refusal.Construct == source.SyntaxFault {
					t.Errorf("%s in the changed file:\n%s", refusal, output.Text)
				}
			}
		}
	})
}

// The parser of Go reads the changed file without the code of this program.
func TestChangedGoFile(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(examples, "go")
	for _, file := range filesIn(t, folder) {
		_, output := readExample(t, folder, file, 1)
		if _, err := parser.ParseFile(token.NewFileSet(), file, output.Text, parser.AllErrors); err != nil {
			t.Errorf("%v\n%s", err, output.Text)
		}
	}
}

// Only a measured language has a changed file. A file without a module does not change.
func TestTextOfTheChangedFile(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		kind    source.Kind
		content string
		want    []byte
	}{
		"Go without a function": {source.KindGo, "package a\n\nconst A = 1\n", []byte("package a\n\nconst A = 1\n")},
		"empty Python file":     {source.KindPython, "", []byte{}},
		"empty TypeScript file": {source.KindTypeScript, "", []byte{}},
		"empty JavaScript file": {source.KindJavaScript, "", []byte{}},
		"empty Lua file":        {source.KindLua, "", []byte{}},
		"shell":                 {source.KindShell, "", nil},
		"SQL":                   {source.KindSQL, "", nil},
		"Makefile":              {source.KindMake, "", nil},
		"Dockerfile":            {source.KindDocker, "", nil},
		"YAML":                  {source.KindYAML, "a: 1\n", nil},
	} {
		output, err := source.Read(test.kind, source.Input{Path: "a", Content: []byte(test.content), First: 1, Recorder: "example"})
		if err != nil || len(output.Modules)+len(output.Refused) > 0 {
			t.Errorf("%s: error %v, got %+v", name, err, output)
		}
		if (output.Text == nil) != (test.want == nil) || !bytes.Equal(output.Text, test.want) {
			t.Errorf("%s: got the text %q, want %q", name, output.Text, test.want)
		}
	}
}

func TestReadRefuses(t *testing.T) {
	t.Parallel()
	for want, test := range map[string]struct {
		kind  source.Kind
		input source.Input
	}{
		"parameter kind: ":  {source.KindNone, source.Input{Path: "a", First: 1}},
		"parameter path: ":  {source.KindGo, source.Input{First: 1}},
		"parameter first: ": {source.KindGo, source.Input{Path: "a"}},
	} {
		if _, err := source.Read(test.kind, test.input); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("got the error %v, want %s", err, want)
		}
	}
	if _, err := source.Read("ruby", source.Input{Path: "a", First: 1}); err == nil || !strings.HasPrefix(err.Error(), "parameter kind: ") {
		t.Errorf("unknown kind: got the error %v", err)
	}
}

func TestReadScripts(t *testing.T) {
	t.Parallel()
	folder := fstest.MapFS{
		"a/b.yml/10.sh":  {Data: []byte("ten")},
		"a/b.yml/9.sh":   {Data: []byte("nine")},
		"c.yml/1.sh":     {Data: []byte("one")},
		"c.yml/notes.md": {Data: []byte("text")},
	}
	got, err := source.ReadScripts(folder, "a/b.yml")
	want := []source.Script{{Name: "9.sh", Content: []byte("nine")}, {Name: "10.sh", Content: []byte("ten")}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("error %v, got %v, want %v", err, got, want)
	}
	if got, err := source.ReadScripts(folder, "absent.yml"); err != nil || len(got) > 0 {
		t.Errorf("without a script: error %v, got %v", err, got)
	}
	_, fault := source.ReadScripts(folder, "c.yml")
	wantError(t, fault, "notes.md")
}

func wantError(t *testing.T, err error, text string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), text) {
		t.Errorf("got the error %v, want one with %q", err, text)
	}
}

// Without its line in the YAML file, a script has no place.
func TestScriptWithoutALine(t *testing.T) {
	t.Parallel()
	output, err := source.Read(source.KindYAML, source.Input{Path: "a.yml", First: 1, Scripts: []source.Script{{Name: "2.sh", Content: []byte("set -e\nls\n")}}})
	want := []source.Refusal{{File: "a.yml", Line: 1, Construct: "script 2.sh without a line"}}
	if err != nil || !reflect.DeepEqual(output.Refused, want) {
		t.Errorf("error %v, got %v, want %v", err, output.Refused, want)
	}
}

const modulesFile = `[
{"number":1,"file":"a.go","name":"F","line":3,"language":"go","complexity":2,"outcomes":[{"decision":1,"name":"true"},{"decision":1,"name":"false"}],"measured":true},
{"number":2,"file":"a.sh","name":"<main>","line":1,"language":"shell","complexity":1,"outcomes":[],"measured":false}
]
`

func TestModulesFile(t *testing.T) {
	t.Parallel()
	want := []source.Module{
		{
			Number: 1, File: "a.go", Name: "F", Line: 3, Language: source.LanguageGo, Complexity: 2,
			Outcomes: []source.Outcome{{Decision: 1, Name: "true"}, {Decision: 1, Name: "false"}}, Measured: true,
		},
		{Number: 2, File: "a.sh", Name: "<main>", Line: 1, Language: source.LanguageShell, Complexity: 1, Outcomes: []source.Outcome{}},
	}
	got, err := source.ReadModules(strings.NewReader(modulesFile))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("error %v, got %+v, want %+v", err, got, want)
	}
	want[1].Outcomes = nil
	written := &strings.Builder{}
	if err := source.WriteModules(written, want); err != nil || written.String() != modulesFile {
		t.Errorf("error %v, got %s, want %s", err, written, modulesFile)
	}
}

func TestModulesFileRefuses(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct{ before, after, want string }{
		"no list":                {modulesFile, "", ""},
		"unknown field":          {`"line":3`, `"line":3,"colour":1`, "colour"},
		"text after the list":    {"\n]\n", "\n]\n[]", ""},
		"wrong number":           {`"number":2`, `"number":3`, "module 2: "},
		"no file":                {`"file":"a.sh"`, `"file":""`, "module 2: "},
		"no name":                {`"name":"F"`, `"name":""`, "module 1: "},
		"wrong line":             {`"line":1`, `"line":0`, "module 2: "},
		"unknown language":       {`"language":"go"`, `"language":"ruby"`, "module 1: "},
		"wrong complexity":       {`"complexity":2`, `"complexity":3`, "module 1: "},
		"no complexity":          {`"complexity":1`, `"complexity":0`, "module 2: "},
		"gap between decisions":  {`{"decision":1,"name":"false"}`, `{"decision":3,"name":"false"}`, "module 1: "},
		"decision without start": {`"outcomes":[]`, `"outcomes":[{"decision":2,"name":"one"}]`, "module 2: "},
	} {
		changed := strings.Replace(modulesFile, test.before, test.after, 1)
		if _, err := source.ReadModules(strings.NewReader(changed)); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got the error %v, want %s", name, err, test.want)
		}
	}
	if err := source.WriteModules(&strings.Builder{}, []source.Module{{Number: 2}}); err == nil {
		t.Error("the writer accepts a wrong module")
	}
}

// fuzz reads random text. No text stops the program, and each result is consistent.
func fuzz(f *testing.F, kind source.Kind, language string) {
	f.Helper()
	for _, folder := range []string{filepath.Join(examples, language), filepath.Join(examples, language, refused)} {
		for _, file := range filesIn(f, folder) {
			if kindOf(f, file) == kind {
				f.Add(contentOf(f, folder, file))
			}
		}
	}
	f.Fuzz(func(t *testing.T, content []byte) {
		input := source.Input{Path: "a/b", Content: content, First: 7, Recorder: "example"}
		if kind == source.KindYAML {
			input.Scripts = []source.Script{{Name: "1.sh", Content: content}}
		}
		output, err := source.Read(kind, input)
		if err != nil {
			t.Fatal(err)
		}
		checkOutput(t, input, output)
	})
}

func FuzzGo(f *testing.F) { fuzz(f, source.KindGo, "go") }

func FuzzPython(f *testing.F) { fuzz(f, source.KindPython, "python") }

func FuzzTypeScript(f *testing.F) { fuzz(f, source.KindTypeScript, "typescript") }

func FuzzJavaScript(f *testing.F) { fuzz(f, source.KindJavaScript, "javascript") }

func FuzzLua(f *testing.F) { fuzz(f, source.KindLua, "lua") }

func FuzzShell(f *testing.F) { fuzz(f, source.KindShell, "shell") }

func FuzzSQL(f *testing.F) { fuzz(f, source.KindSQL, "sql") }

func FuzzMake(f *testing.F) {
	f.Add([]byte(" \t()\t@\x00\x00\x00\x00\x01%@\x00"))
	fuzz(f, source.KindMake, "shell")
}

func FuzzDocker(f *testing.F) { fuzz(f, source.KindDocker, "shell") }

func FuzzYAML(f *testing.F) {
	f.Add([]byte("set -e\n# line: 12\nif a && b; then c; fi\n"))
	fuzz(f, source.KindYAML, "shell")
}
