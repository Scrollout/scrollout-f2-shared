// Command crapscore calculates the CRAP score of each own module of a repository. It fails if a score is above 30.
//
//	crapscore instrument --config crap.yaml --out <folder> [--scripts <folder>] [--recorder <language>=<file>]... < <list of files>
//	crapscore report     --config crap.yaml --in  <folder> [--report-only]
//
// "instrument" writes a copy of the repository that records the path of each call. After the tests of the copy, "report" compares
// the score of each module with the limit.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/config"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/paths"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/report"
	"github.com/Scrollout/scrollout-f2-shared/checks/crapscore/source"
)

const usage = `usage: crapscore instrument --config <file> --out <folder> [--scripts <folder>] [--recorder <language>=<file>]... < <list of files>
       crapscore report --config <file> --in <folder> [--report-only]`

// The files and folders of a measurement.
const (
	nameOfTree     = "tree"
	nameOfPaths    = "paths"
	nameOfPassed   = "passed"
	nameOfRecorder = "recorder"
	nameOfModules  = "modules.json"
	nameOfTable    = "report.tsv"
)

// surroundings are the parts of the system that a command uses. The tests replace them.
type surroundings struct {
	// folder is the root of the repository. Each relative path of an argument starts here.
	folder string
	input  io.Reader
	output io.Writer
	faults io.Writer
}

// usageFault is a wrong argument, or a wrong crap.yaml.
type usageFault struct{ error }

type reportOptions struct {
	config, in string
	reportOnly bool
}

func main() {
	os.Exit(run(os.Args[1:], surroundings{folder: ".", input: os.Stdin, output: os.Stdout, faults: os.Stderr}))
}

// run gives the exit code: 0 if the command passed, 1 for a failure, and 2 for a wrong call.
func run(arguments []string, at surroundings) int {
	hasPassed, err := execute(arguments, at)
	if err != nil {
		_, _ = fmt.Fprintln(at.faults, err)
	}
	if _, isUsage := errors.AsType[usageFault](err); isUsage {
		return 2
	}
	if err != nil || !hasPassed {
		return 1
	}
	return 0
}

func execute(arguments []string, at surroundings) (hasPassed bool, err error) {
	if len(arguments) == 0 {
		return false, wrongArgument("no command")
	}
	switch command := arguments[0]; command {
	case "instrument":
		options, err := parseInstrument(arguments[1:])
		if err != nil {
			return false, err
		}
		return true, instrument(options, at)
	case "report":
		options, err := parseReport(arguments[1:])
		if err != nil {
			return false, err
		}
		return writeReport(options, at)
	default:
		return false, wrongArgument(fmt.Sprintf("unknown command %q", command))
	}
}

func wrongArgument(fault string) error { return usageFault{errors.New(fault + "\n" + usage)} }

func parseInstrument(arguments []string) (instrumentOptions, error) {
	var options instrumentOptions
	flags := flag.NewFlagSet("instrument", flag.ContinueOnError)
	flags.StringVar(&options.config, "config", "", "")
	flags.StringVar(&options.out, "out", "", "")
	flags.StringVar(&options.scripts, "scripts", "", "")
	flags.Func("recorder", "", func(value string) error {
		language, file, _ := strings.Cut(value, "=")
		if !source.Language(language).IsMeasured() || file == "" {
			return fmt.Errorf("wrong recorder %q, use <language>=<file>", value)
		}
		options.recorders = append(options.recorders, recorder{language: source.Language(language), path: file})
		return nil
	})
	return options, parse(flags, arguments, "config", "out")
}

func parseReport(arguments []string) (reportOptions, error) {
	var options reportOptions
	flags := flag.NewFlagSet("report", flag.ContinueOnError)
	flags.StringVar(&options.config, "config", "", "")
	flags.StringVar(&options.in, "in", "", "")
	flags.BoolVar(&options.reportOnly, "report-only", false, "")
	return options, parse(flags, arguments, "config", "in")
}

// parse reads the options of a command. Each option in the list "needed" must have a value.
func parse(flags *flag.FlagSet, arguments []string, needed ...string) error {
	// The error has the text of the fault, and run writes it.
	flags.SetOutput(io.Discard)
	if err := flags.Parse(arguments); err != nil {
		return wrongArgument(err.Error())
	}
	if flags.NArg() > 0 {
		return wrongArgument(fmt.Sprintf("unexpected argument %q", flags.Arg(0)))
	}
	for _, name := range needed {
		if flags.Lookup(name).Value.String() == "" {
			return wrongArgument(flags.Name() + " needs --" + name)
		}
	}
	return nil
}

// place gives the path of an argument for the calls of the system.
func (s surroundings) place(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(s.folder, path)
}

// readSettings reads crap.yaml. Each line of its error starts with the path of the file.
func readSettings(path string, at surroundings) (config.Config, error) {
	content, err := os.ReadFile(at.place(path))
	if err != nil {
		return config.Config{}, usageFault{fmt.Errorf("%s: %w", path, err)}
	}
	settings, err := config.Read(content)
	if err != nil {
		return config.Config{}, usageFault{errors.New(path + ": " + strings.ReplaceAll(err.Error(), "\n", "\n"+path+": "))}
	}
	return settings, nil
}

// writeReport compares the scores with the limit. It says if the check passed.
func writeReport(options reportOptions, at surroundings) (hasPassed bool, err error) {
	settings, err := readSettings(options.config, at)
	if err != nil {
		return false, err
	}
	folder := at.place(options.in)
	table := filepath.Join(folder, nameOfTable)
	// The table of an earlier run must not stay after a failure.
	if err = os.Remove(table); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	measured, err := readMeasurement(os.DirFS(folder), settings.Groups)
	if err != nil {
		return false, err
	}
	repository, err := os.OpenRoot(at.folder)
	if err != nil {
		return false, err
	}
	defer func() { _ = repository.Close() }()
	result, err := report.New(settings, measured, report.Settings{
		ReportOnly: options.reportOnly,
		Table:      filepath.Join(options.in, nameOfTable),
		// The file system of the repository refuses each path that leaves it.
		Exists: func(path string) bool { return isIn(repository.FS(), path) },
	})
	if err != nil {
		return false, err
	}
	// The text comes first, so it is there also if the table has no place.
	_, err = io.WriteString(at.output, result.Output)
	if result.Table != "" {
		err = errors.Join(err, os.WriteFile(table, []byte(result.Table), 0o600))
	}
	return !result.Failed, err
}

func isIn(folder fs.FS, path string) bool {
	_, err := fs.Stat(folder, path)
	return err == nil
}

// readMeasurement reads what "instrument" and the tests wrote. A wrong row is a fault of the measurement, and not an error.
func readMeasurement(folder fs.FS, groups []config.Group) (report.Measurement, error) {
	list, err := folder.Open(nameOfModules)
	if errors.Is(err, fs.ErrNotExist) {
		return report.Measurement{}, errors.New(nameOfModules + " does not exist, start instrument first")
	}
	if err != nil {
		return report.Measurement{}, err
	}
	defer func() { _ = list.Close() }()
	modules, err := source.ReadModules(list)
	if err != nil {
		return report.Measurement{}, fmt.Errorf("%s: %w", nameOfModules, err)
	}
	measured := report.Measurement{Modules: modules}
	for _, group := range groups {
		if isIn(folder, nameOfPassed+"/"+group.Name) {
			measured.Passed = append(measured.Passed, group.Name)
		}
	}
	measured.Tested, measured.Faults, err = readRows(folder, modules)
	return measured, err
}

// readRows calculates the tested paths of each module from the rows of all processes. It also gives the text of each wrong row.
func readRows(folder fs.FS, modules []source.Module) (tested map[source.Number]source.TestedPaths, wrong []string, err error) {
	rows, err := paths.New(modules)
	if err != nil {
		return nil, nil, err
	}
	// Glob sorts the names.
	files, err := fs.Glob(folder, nameOfPaths+"/*.tsv")
	if err != nil {
		return nil, nil, err
	}
	var faults []error
	for _, name := range files {
		faults = append(faults, readProcess(folder, name, rows))
	}
	tested = map[source.Number]source.TestedPaths{}
	for _, module := range modules {
		number, err := rows.Tested(module.Number)
		faults = append(faults, err)
		tested[module.Number] = number
	}
	if err := errors.Join(faults...); err != nil {
		return tested, strings.Split(err.Error(), "\n"), nil
	}
	return tested, nil, nil
}

func readProcess(folder fs.FS, name string, rows *paths.Rows) error {
	file, err := folder.Open(name)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	defer func() { _ = file.Close() }()
	return rows.Read(name, file)
}
