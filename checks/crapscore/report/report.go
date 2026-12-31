package report

import (
	"cmp"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/config"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

// permittedRule is the rule of the constitution that a deviation can name.
const permittedRule = "XXXI"

// Measurement is the result of the tests.
type Measurement struct {
	Modules []source.Module
	// Tested has no entry for a module that no test executes.
	Tested map[source.Number]source.TestedPaths
	// Passed has the names of the test groups that passed.
	Passed []string
	// Faults has one text for each fault of the rows.
	Faults []string
}

// Settings says how the report works.
type Settings struct {
	// ReportOnly permits a module above the limit. Each other failure stays.
	ReportOnly bool
	// Table is the path of the file with all modules. The last line of the output names it.
	Table string
	// Exists says if a location of a deviation exists in the repository.
	Exists func(path string) bool
}

// Report is the result of the check.
type Report struct {
	Output string
	// Table has one line for each module. It is empty if the measurement is not complete.
	Table  string
	Failed bool
}

type result string

const (
	within   result = "within"
	above    result = "above"
	accepted result = "deviation"
)

// entry is one line of the table.
type entry struct {
	module source.Module
	score  Score
	exact  *big.Rat
	result result
}

// key names a module without its line, because each edit can change the line.
type key struct{ file, name string }

// New compares each score with the limit and with the deviations. It shows all failures, not only the first one.
func New(settings config.Config, measurement Measurement, how Settings) (Report, error) {
	if err := errors.Join(
		source.Parameter("how", how.Exists != nil, "set the function Exists"),
		source.Parameter("how", how.Table != "", "set the path of the table"),
	); err != nil {
		return Report{}, err
	}
	entries, err := entriesOf(measurement)
	if err != nil {
		return Report{}, err
	}
	failures := failuresOf(settings.Groups, measurement)
	isComplete := len(failures) == 0
	deviations, faults := apply(settings.Deviations, entries, how.Exists, isComplete)
	failures = append(failures, faults...)
	lines := append([]string{"== crap: scores"}, linesOf(settings.Groups)...)
	if !isComplete {
		lines = append(lines, failures...)
		lines = append(lines, "No score is reported, because the measurement is not complete.")
		return Report{Output: textOf(lines), Failed: true}, nil
	}
	lines = append(lines, deviations...)
	modulesAbove := linesAbove(entries)
	lines = append(lines, modulesAbove...)
	lines = append(lines, failures...)
	lines = append(lines, fmt.Sprintf("%d modules, %d above the limit, %d deviations. All modules: %s",
		len(entries), len(modulesAbove), len(deviations), how.Table))
	return Report{
		Output: textOf(lines),
		Table:  tableOf(entries),
		Failed: len(failures) > 0 || len(modulesAbove) > 0 && !how.ReportOnly,
	}, nil
}

// entriesOf gives the modules in the order of the table: the highest exact score first, then the file, the line, and the name.
func entriesOf(measurement Measurement) ([]*entry, error) {
	var all []*entry
	for _, module := range measurement.Modules {
		score, err := ScoreOf(module, measurement.Tested[module.Number])
		if err != nil {
			return nil, fmt.Errorf("module %d: %w", module.Number, err)
		}
		found := &entry{module: module, score: score, exact: score.exact(), result: above}
		if score.IsWithin() {
			found.result = within
		}
		all = append(all, found)
	}
	slices.SortStableFunc(all, func(a, b *entry) int {
		return cmp.Or(
			b.exact.Cmp(a.exact),
			cmp.Compare(a.module.File, b.module.File),
			cmp.Compare(a.module.Line, b.module.Line),
			cmp.Compare(a.module.Name, b.module.Name),
		)
	})
	return all, nil
}

// failuresOf gives each reason why the measurement is not complete.
func failuresOf(groups []config.Group, measurement Measurement) []string {
	var all []string
	for _, group := range groups {
		if group.Counts && !slices.Contains(measurement.Passed, group.Name) {
			all = append(all, fmt.Sprintf("test group %s: it failed or did not end", group.Name))
		}
	}
	return append(all, measurement.Faults...)
}

// linesOf names the groups that count, and the other ones with their reason.
func linesOf(groups []config.Group) []string {
	var counting, others []string
	for _, group := range groups {
		reason := onOneLine(group.Reason)
		switch {
		case group.Counts:
			counting = append(counting, group.Name)
		case reason == "":
			others = append(others, group.Name)
		default:
			others = append(others, fmt.Sprintf("%s (%s)", group.Name, reason))
		}
	}
	return []string{"Count for the coverage: " + listOf(counting), "Do not count: " + listOf(others)}
}

func listOf(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// apply gives the line of each accepted deviation, and all faults of the other ones. It changes the result of an accepted module.
// Without a complete measurement, no score counts.
func apply(deviations []config.Deviation, entries []*entry, exists func(string) bool, isComplete bool) (lines, faults []string) {
	modules := map[key]*entry{}
	for _, found := range entries {
		modules[key{found.module.File, found.module.Name}] = found
	}
	places := map[key][]string{}
	for index, deviation := range deviations {
		name := key{deviation.File, deviation.Name}
		places[name] = append(places[name], strconv.Itoa(index+1))
	}
	for index, deviation := range deviations {
		name := key{deviation.File, deviation.Name}
		found := modules[name]
		wrong := faultsOfDetails(deviation, exists)
		if fault := faultOfModule(deviation.Name, found, isComplete); fault != "" {
			wrong = append(wrong, fault)
		}
		for _, fault := range wrong {
			faults = append(faults, fmt.Sprintf("deviation %d (%s %s): %s", index+1, name.file, name.name, fault))
		}
		if isComplete && len(wrong) == 0 && len(places[name]) == 1 {
			found.result = accepted
			lines = append(lines, found.line()+" Deviation: "+onOneLine(deviation.Reason))
		}
	}
	return lines, append(faults, severalFor(deviations, places)...)
}

// severalFor names all deviations of a module that has more than one, in the order of the first ones.
func severalFor(deviations []config.Deviation, places map[key][]string) []string {
	var all []string
	for index, deviation := range deviations {
		numbers := places[key{deviation.File, deviation.Name}]
		if len(numbers) > 1 && numbers[0] == strconv.Itoa(index+1) {
			all = append(all, fmt.Sprintf("deviations %s (%s %s): only one is possible for a module",
				strings.Join(numbers, ", "), deviation.File, deviation.Name))
		}
	}
	return all
}

// faultsOfDetails checks the parts of a deviation that need no module.
func faultsOfDetails(deviation config.Deviation, exists func(string) bool) []string {
	var all []string
	for _, detail := range []struct{ name, text string }{
		{"rule", deviation.Rule},
		{"circumstances", deviation.Circumstances},
		{"reason", deviation.Reason},
		{"precautions", deviation.Precautions},
		{"locations", strings.Join(deviation.Locations, "")},
	} {
		if strings.TrimSpace(detail.text) == "" {
			all = append(all, fmt.Sprintf("the detail %s is missing", detail.name))
		}
	}
	if rule := deviation.Rule; strings.TrimSpace(rule) != "" && rule != permittedRule {
		all = append(all, fmt.Sprintf("the rule is %q, not %q", rule, permittedRule))
	}
	if len(deviation.Locations) > 0 && !slices.Contains(deviation.Locations, deviation.File) {
		all = append(all, "the locations do not contain "+deviation.File)
	}
	for _, location := range deviation.Locations {
		if !exists(location) {
			all = append(all, fmt.Sprintf("the location %s does not exist", location))
		}
	}
	return all
}

// faultOfModule gives the reason why a deviation cannot belong to its module, or nothing. The module is nil if it does not exist.
func faultOfModule(name string, found *entry, isComplete bool) string {
	switch {
	case hasPosition(name):
		return "the name contains a position, give the module a name of its own"
	case found == nil:
		return "no module has this file and name"
	case isComplete && found.score.IsWithin():
		return fmt.Sprintf("the module is within the limit with the score %s, remove the deviation", found.score)
	default:
		return ""
	}
}

// hasPosition finds a number that depends on the other functions of the file: F/1, F#2, or <script 3>. The name of a private field
// such as Class.#field has none.
func hasPosition(name string) bool {
	return regexp.MustCompile(`[/#]\d+(?:[/#]|$)|<script \d+>`).MatchString(name)
}

// line is the start of each line about a module.
func (e *entry) line() string {
	coverage := "coverage not measured"
	if e.module.Measured {
		coverage = fmt.Sprintf("tested paths %d", e.score.tested)
	}
	return fmt.Sprintf("%s:%d %s: score %s, complexity %d, %s.", e.module.File, e.module.Line, e.module.Name, e.score, e.score.complexity, coverage)
}

func linesAbove(entries []*entry) []string {
	var all []string
	for _, found := range entries {
		if found.result == above {
			all = append(all, found.line()+" "+solutionFor(found.score))
		}
	}
	return all
}

func solutionFor(score Score) string {
	missing, canPass := score.Missing()
	switch {
	case !canPass:
		return "A split is necessary."
	case missing == 1:
		return "One more independent path is necessary. " +
			"If no input can execute one, remove the unnecessary decision or split the module."
	default:
		return fmt.Sprintf("%d more independent paths are necessary. "+
			"If no input can execute one of them, remove the unnecessary decision or split the module.", missing)
	}
}

func tableOf(entries []*entry) string {
	var table strings.Builder
	for _, found := range entries {
		_, _ = fmt.Fprintf(&table, "%s\t%d\t%d\t%s\t%s:%d\t%s\t%s\n", found.score, found.score.complexity, found.score.tested,
			found.score.Coverage(), found.module.File, found.module.Line, found.module.Name, found.result)
	}
	return table.String()
}

func textOf(lines []string) string { return strings.Join(lines, "\n") + "\n" }

// onOneLine replaces each line break of a reason, because a YAML text can have several lines.
func onOneLine(text string) string { return strings.Join(strings.Fields(text), " ") }
