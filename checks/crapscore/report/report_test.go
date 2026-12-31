package report_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/config"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/report"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

const (
	table = ".cache/crap/report.tsv"
	// onePath is the end of the line of a module that needs one more path.
	onePath = "One more independent path is necessary. " +
		"If no input can execute one, remove the unnecessary decision or split the module."
)

// run is one report of the tests. Its modules get their numbers from their order.
type run struct {
	settings    config.Config
	measurement report.Measurement
	reportOnly  bool
}

func (r *run) add(file string, line int, name string, complexity source.Complexity, tested source.TestedPaths) {
	number := source.Number(len(r.measurement.Modules) + 1)
	r.measurement.Modules = append(r.measurement.Modules, source.Module{
		Number: number, File: file, Name: name, Line: line, Language: source.LanguageGo, Complexity: complexity, Measured: true,
	})
	if r.measurement.Tested == nil {
		r.measurement.Tested = map[source.Number]source.TestedPaths{}
	}
	r.measurement.Tested[number] = tested
}

func (r *run) addUnmeasured(file string, line int, name string, complexity source.Complexity) {
	r.measurement.Modules = append(r.measurement.Modules, source.Module{
		Number: source.Number(len(r.measurement.Modules) + 1), File: file, Name: name, Line: line, Language: source.LanguageShell, Complexity: complexity,
	})
}

func (r *run) report(t *testing.T) report.Report {
	t.Helper()
	exists := func(path string) bool { return path == "a.go" || path == "docs/b.md" }
	made, err := report.New(r.settings, r.measurement, report.Settings{ReportOnly: r.reportOnly, Table: table, Exists: exists})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

// want compares the complete report. The three first lines are the same for a configuration without groups.
func (r *run) want(t *testing.T, hasFailed bool, lines ...string) {
	t.Helper()
	made := r.report(t)
	want := "== crap: scores\nCount for the coverage: none\nDo not count: none\n" + strings.Join(lines, "\n") + "\n"
	if made.Output != want {
		t.Errorf("got\n%swant\n%s", made.Output, want)
	}
	if made.Failed != hasFailed {
		t.Errorf("failed: got %t, want %t", made.Failed, hasFailed)
	}
}

func deviation(name string) config.Deviation {
	return config.Deviation{
		File: "a.go", Name: name, Rule: "XXXI", Circumstances: "One", Reason: "Two", Precautions: "Three", Locations: []string{"a.go", "docs/b.md"},
	}
}

func summary(modules, above, deviations int) string {
	return fmt.Sprintf("%d modules, %d above the limit, %d deviations. All modules: %s", modules, above, deviations, table)
}

func TestReport(t *testing.T) {
	t.Parallel()
	r := run{settings: config.Config{
		Groups: []config.Group{
			{Name: "go-config-api", Counts: true},
			{Name: "acceptance", Reason: "Needs the complete system"},
			{Name: "lua", Counts: true},
			{Name: "filter"},
		},
		Deviations: []config.Deviation{deviation("G")},
	}}
	r.measurement.Passed = []string{"lua", "go-config-api"}
	r.add("admin-ui/login/provider.go", 149, "Provider.Refresh", 10, 4)
	r.add("a.go", 5, "F", 6, 1)
	r.addUnmeasured("tools/check-node.sh", 1, "<main>", 19)
	r.add("a.go", 9, "G", 7, 0)
	made := r.report(t)
	wantOutput := `== crap: scores
Count for the coverage: go-config-api, lua
Do not count: acceptance (Needs the complete system), filter
a.go:9 G: score 56.00, complexity 7, tested paths 0. Deviation: Two
tools/check-node.sh:1 <main>: score 380.00, complexity 19, coverage not measured. A split is necessary.
admin-ui/login/provider.go:149 Provider.Refresh: score 31.60, complexity 10, tested paths 4. ` + onePath + `
4 modules, 2 above the limit, 1 deviations. All modules: .cache/crap/report.tsv
`
	wantTable := "380.00\t19\t0\tnot measured\ttools/check-node.sh:1\t<main>\tabove\n" +
		"56.00\t7\t0\t0.00\ta.go:9\tG\tdeviation\n" +
		"31.60\t10\t4\t0.40\tadmin-ui/login/provider.go:149\tProvider.Refresh\tabove\n" +
		"26.83\t6\t1\t0.17\ta.go:5\tF\twithin\n"
	if made.Output != wantOutput {
		t.Errorf("got\n%swant\n%s", made.Output, wantOutput)
	}
	if made.Table != wantTable {
		t.Errorf("got\n%swant\n%s", made.Table, wantTable)
	}
	if !made.Failed {
		t.Error("the report did not fail")
	}
}

// Equal scores have the order of path, line, and name. The line is a number, not a text.
func TestOrderOfTheTable(t *testing.T) {
	t.Parallel()
	r := run{}
	r.add("b.go", 1, "A", 1, 1)
	r.add("a.go", 10, "A", 1, 1)
	r.add("a.go", 9, "B", 1, 1)
	r.add("a.go", 9, "A", 1, 1)
	// Both show 27.04, but the exact score of the second one is higher.
	r.add("c.go", 1, "A", 27, 26)
	r.add("d.go", 1, "A", 26, 23)
	var places []string
	for line := range strings.Lines(r.report(t).Table) {
		columns := strings.Split(strings.TrimSpace(line), "\t")
		places = append(places, columns[4]+" "+columns[5])
	}
	want := []string{"d.go:1 A", "c.go:1 A", "a.go:9 A", "a.go:9 B", "a.go:10 A", "b.go:1 A"}
	if !slices.Equal(places, want) {
		t.Errorf("got %q, want %q", places, want)
	}
}

// A module without a tested path is in the report as measured.
func TestModuleThatNoTestExecutes(t *testing.T) {
	t.Parallel()
	r := run{}
	r.add("a.go", 5, "F", 5, 0)
	r.measurement.Tested = nil
	if got, want := r.report(t).Table, "30.00\t5\t0\t0.00\ta.go:5\tF\twithin\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	r.want(t, false, summary(1, 0, 0))
}

func TestModulesAboveTheLimit(t *testing.T) {
	t.Parallel()
	r := run{}
	r.add("a.go", 5, "F", 31, 31)
	r.add("a.go", 7, "G", 8, 0)
	r.add("a.go", 9, "H", 6, 0)
	r.addUnmeasured("a.sh", 1, "<main>", 6)
	lines := []string{
		"a.go:7 G: score 72.00, complexity 8, tested paths 0. 3 more independent paths are necessary. " +
			"If no input can execute one of them, remove the unnecessary decision or split the module.",
		"a.go:9 H: score 42.00, complexity 6, tested paths 0. " + onePath,
		"a.sh:1 <main>: score 42.00, complexity 6, coverage not measured. A split is necessary.",
		"a.go:5 F: score 31.00, complexity 31, tested paths 31. A split is necessary.",
		summary(4, 4, 0),
	}
	r.want(t, true, lines...)
	// This option permits only such a module.
	r.reportOnly = true
	r.want(t, false, lines...)
}

func TestAcceptedDeviation(t *testing.T) {
	t.Parallel()
	r := run{settings: config.Config{Deviations: []config.Deviation{deviation("F"), deviation("<main>"), deviation("Class.#field")}}}
	r.add("a.go", 5, "F", 31, 31)
	r.addUnmeasured("a.go", 1, "<main>", 6)
	r.add("a.go", 7, "Class.#field", 6, 0)
	r.want(t, false,
		"a.go:5 F: score 31.00, complexity 31, tested paths 31. Deviation: Two",
		"a.go:1 <main>: score 42.00, complexity 6, coverage not measured. Deviation: Two",
		"a.go:7 Class.#field: score 42.00, complexity 6, tested paths 0. Deviation: Two",
		summary(3, 0, 3))
}

// Each fault of a deviation is a failure, also with the option that permits a module above the limit.
func TestWrongDeviation(t *testing.T) {
	t.Parallel()
	for want, change := range map[string]func(*config.Deviation){
		"the detail rule is missing":                 func(d *config.Deviation) { d.Rule = "" },
		"the detail circumstances is missing":        func(d *config.Deviation) { d.Circumstances = "" },
		"the detail reason is missing":               func(d *config.Deviation) { d.Reason = " " },
		"the detail precautions is missing":          func(d *config.Deviation) { d.Precautions = "" },
		"the detail locations is missing":            func(d *config.Deviation) { d.Locations = nil },
		`the rule is "XXX", not "XXXI"`:              func(d *config.Deviation) { d.Rule = "XXX" },
		"the locations do not contain a.go":          func(d *config.Deviation) { d.Locations = []string{"docs/b.md"} },
		"the location docs/absent.md does not exist": func(d *config.Deviation) { d.Locations = []string{"a.go", "docs/absent.md"} },
	} {
		wrong := deviation("F")
		change(&wrong)
		r := run{settings: config.Config{Deviations: []config.Deviation{wrong}}, reportOnly: true}
		r.add("a.go", 5, "F", 6, 0)
		r.want(t, true, "a.go:5 F: score 42.00, complexity 6, tested paths 0. "+onePath, "deviation 1 (a.go F): "+want, summary(1, 1, 0))
	}
}

func TestOutdatedDeviation(t *testing.T) {
	t.Parallel()
	other := deviation("F")
	other.File, other.Locations = "docs/b.md", []string{"docs/b.md"}
	r := run{settings: config.Config{Deviations: []config.Deviation{deviation("F"), deviation("Gone"), other}}, reportOnly: true}
	r.add("a.go", 5, "F", 5, 5)
	r.want(t, true,
		"deviation 1 (a.go F): the module is within the limit with the score 5.00, remove the deviation",
		"deviation 2 (a.go Gone): no module has this file and name",
		"deviation 3 (docs/b.md F): no module has this file and name",
		summary(1, 0, 0))
}

func TestSeveralDeviationsForOneModule(t *testing.T) {
	t.Parallel()
	r := run{settings: config.Config{Deviations: []config.Deviation{deviation("F"), deviation("G"), deviation("F")}}, reportOnly: true}
	r.add("a.go", 5, "F", 6, 0)
	r.add("a.go", 7, "G", 6, 0)
	r.want(t, true,
		"a.go:7 G: score 42.00, complexity 6, tested paths 0. Deviation: Two",
		"a.go:5 F: score 42.00, complexity 6, tested paths 0. "+onePath,
		"deviations 1, 3 (a.go F): only one is possible for a module",
		summary(2, 1, 1))
}

// Such a name belongs to another module after a change of the file.
func TestDeviationWithAPosition(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"F/1", "F/1/12", "init#2", "init#2/1", "<script 3>", "<script 3>/F", "F/1#2"} {
		r := run{settings: config.Config{Deviations: []config.Deviation{deviation(name)}}, reportOnly: true}
		r.add("a.go", 5, name, 6, 0)
		r.want(t, true,
			"a.go:5 "+name+": score 42.00, complexity 6, tested paths 0. "+onePath,
			"deviation 1 (a.go "+name+"): the name contains a position, give the module a name of its own",
			summary(1, 1, 0))
	}
}

// One run shows all failures.
func TestAllFailures(t *testing.T) {
	t.Parallel()
	wrong := deviation("Gone")
	wrong.Circumstances, wrong.Locations = "", []string{"absent.go", "gone.go"}
	r := run{settings: config.Config{Deviations: []config.Deviation{wrong, deviation("G"), deviation("F/1"), deviation("G")}}}
	r.add("a.go", 5, "F", 6, 0)
	r.add("a.go", 7, "G", 1, 1)
	r.want(t, true,
		"a.go:5 F: score 42.00, complexity 6, tested paths 0. "+onePath,
		"deviation 1 (a.go Gone): the detail circumstances is missing",
		"deviation 1 (a.go Gone): the locations do not contain a.go",
		"deviation 1 (a.go Gone): the location absent.go does not exist",
		"deviation 1 (a.go Gone): the location gone.go does not exist",
		"deviation 1 (a.go Gone): no module has this file and name",
		"deviation 2 (a.go G): the module is within the limit with the score 1.00, remove the deviation",
		"deviation 3 (a.go F/1): the name contains a position, give the module a name of its own",
		"deviation 4 (a.go G): the module is within the limit with the score 1.00, remove the deviation",
		"deviations 2, 4 (a.go G): only one is possible for a module",
		summary(2, 1, 0))
}

// If a test failed, no score is reported as passed. Too few tested paths then say nothing about a module.
func TestIncompleteMeasurement(t *testing.T) {
	t.Parallel()
	const last = "No score is reported, because the measurement is not complete.\n"
	for name, test := range map[string]struct {
		passed, faults []string
		want           string
	}{
		"group":        {[]string{"go"}, nil, "test group lua: it failed or did not end\n"},
		"other group":  {[]string{"go", "Lua", "acceptance"}, nil, "test group lua: it failed or did not end\n"},
		"wrong row":    {[]string{"go", "lua"}, []string{"paths/a.tsv:3: unknown module 99"}, "paths/a.tsv:3: unknown module 99\n"},
		"both of them": {[]string{"lua"}, []string{"a.tsv:1: x", "a.tsv:2: y"}, "test group go: it failed or did not end\na.tsv:1: x\na.tsv:2: y\n"},
	} {
		r := run{reportOnly: true, settings: config.Config{
			Groups:     []config.Group{{Name: "go", Counts: true}, {Name: "lua", Counts: true}, {Name: "acceptance", Reason: "Slow"}},
			Deviations: []config.Deviation{deviation("G"), deviation("Gone")},
		}}
		r.add("a.go", 5, "F", 6, 0)
		r.add("a.go", 7, "G", 6, 6)
		r.measurement.Passed, r.measurement.Faults = test.passed, test.faults
		want := "== crap: scores\nCount for the coverage: go, lua\nDo not count: acceptance (Slow)\n" + test.want +
			"deviation 2 (a.go Gone): no module has this file and name\n" + last
		if made := r.report(t); made.Output != want || made.Table != "" || !made.Failed {
			t.Errorf("%s: failed %t, table %q, got\n%swant\n%s", name, made.Failed, made.Table, made.Output, want)
		}
	}
}

func TestNewRefuses(t *testing.T) {
	t.Parallel()
	exists := func(string) bool { return true }
	impossible := report.Measurement{
		Modules: []source.Module{{Number: 1, File: "a.go", Name: "F", Line: 1, Complexity: 2, Measured: true}},
		Tested:  map[source.Number]source.TestedPaths{1: 3},
	}
	for name, test := range map[string]struct {
		measurement report.Measurement
		settings    report.Settings
	}{
		"no function for the locations":  {report.Measurement{}, report.Settings{Table: table}},
		"no path of the table":           {report.Measurement{}, report.Settings{Exists: exists}},
		"more paths than the complexity": {impossible, report.Settings{Table: table, Exists: exists}},
	} {
		if _, err := report.New(config.Config{}, test.measurement, test.settings); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The examples have the score, the coverage, the result, and the order that somebody calculated by hand.
func TestExamples(t *testing.T) {
	t.Parallel()
	for _, language := range []string{"go", "python", "typescript", "javascript", "lua", "shell", "sql"} {
		_ = t.Run(language, func(t *testing.T) {
			t.Parallel()
			want, err := os.ReadFile(filepath.Join("..", "testdata", language, "expected.tsv")) //nolint:gosec // G304: the test names the file.
			if err != nil {
				t.Fatal(err)
			}
			r := run{}
			// The other order shows that the report sorts the lines.
			lines := strings.Split(strings.TrimSuffix(string(want), "\n"), "\n")
			slices.Reverse(lines)
			for _, line := range lines {
				r.addExample(t, line)
			}
			if got := r.report(t).Table; got != string(want) {
				t.Errorf("got\n%swant\n%s", got, want)
			}
		})
	}
}

func (r *run) addExample(t *testing.T, line string) {
	t.Helper()
	columns := strings.Split(line, "\t")
	if len(columns) != 7 {
		t.Fatalf("the line has %d columns: %q", len(columns), line)
	}
	file, place, _ := strings.Cut(columns[4], ":")
	complexity, tested, start := numberOf(t, columns[1]), numberOf(t, columns[2]), numberOf(t, place)
	if columns[3] == "not measured" {
		r.addUnmeasured(file, start, columns[5], source.Complexity(complexity))
		return
	}
	r.add(file, start, columns[5], source.Complexity(complexity), source.TestedPaths(tested))
}

func numberOf(t *testing.T, text string) int {
	t.Helper()
	number, err := strconv.Atoi(text)
	if err != nil {
		t.Fatal(err)
	}
	return number
}
