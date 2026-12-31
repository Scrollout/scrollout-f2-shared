// Package source reads the code of each language. It finds the modules with their decisions, and inserts the calls of a recorder.
package source

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Complexity is the cyclomatic complexity of a module, from 1.
type Complexity int

// TestedPaths is the number of independent paths that the tests execute, from 0 to the complexity.
type TestedPaths int

// Number is the number of a module in one measurement, from 1.
type Number int

// Column is the place of a count in the row of a call. 0 is the constant 1. The outcome with the index i has the column i+1.
type Column int

// Language is the language of a module.
type Language string

// The languages of the modules.
const (
	LanguageGo         Language = "go"
	LanguagePython     Language = "python"
	LanguageTypeScript Language = "typescript"
	LanguageJavaScript Language = "javascript"
	LanguageLua        Language = "lua"
	LanguageShell      Language = "shell"
	LanguageAwk        Language = "awk"
	LanguageSQL        Language = "sql"
)

// IsMeasured says that a recorder exists for the language.
func (l Language) IsMeasured() bool {
	return slices.Contains([]Language{LanguageGo, LanguagePython, LanguageTypeScript, LanguageJavaScript, LanguageLua}, l)
}

func (l Language) isKnown() bool {
	return l.IsMeasured() || slices.Contains([]Language{LanguageShell, LanguageAwk, LanguageSQL}, l)
}

// Kind says how to read a file.
type Kind string

// The kinds of files. A file with the kind none has no own code.
const (
	KindGo         Kind = "go"
	KindPython     Kind = "python"
	KindTypeScript Kind = "typescript"
	KindJavaScript Kind = "javascript"
	KindLua        Kind = "lua"
	KindShell      Kind = "shell"
	KindSQL        Kind = "sql"
	KindMake       Kind = "make"
	KindDocker     Kind = "docker"
	KindYAML       Kind = "yaml"
	KindNone       Kind = "none"
)

// IsKnown says that a file can have this kind.
func (k Kind) IsKnown() bool { return k == KindNone || readerOf(k) != nil }

// Outcome is one result of a decision. Its count is one column of a row.
type Outcome struct {
	// Decision is the number of the decision in the module, from 1, without a gap.
	Decision int `json:"decision"`
	// Name is for people, e.g. "true", "next", or "case 1".
	Name string `json:"name"`
}

// Module is one function, or the code outside each function.
type Module struct {
	Number     Number     `json:"number"`
	File       string     `json:"file"`
	Name       string     `json:"name"`
	Line       int        `json:"line"`
	Language   Language   `json:"language"`
	Complexity Complexity `json:"complexity"`
	Outcomes   []Outcome  `json:"outcomes"`
	Measured   bool       `json:"measured"`
}

// Columns gives the length of a row, without the number of the module.
func (m Module) Columns() int { return 1 + len(m.Outcomes) }

// Parameter gives an error that names the parameter, unless its value is valid. The rule says which values are.
//
//assertions:check
func Parameter(name string, isValid bool, rule string) error {
	if isValid {
		return nil
	}
	return fmt.Errorf("parameter %s: %s", name, rule)
}

// WriteModules writes one JSON list, with each module on a line of its own.
func WriteModules(to io.Writer, modules []Module) error {
	if err := Parameter("to", to != nil, "nil is not a value for it"); err != nil {
		return err
	}
	if err := checkModules(modules); err != nil {
		return err
	}
	lines := make([]string, 0, len(modules))
	for _, module := range modules {
		if module.Outcomes == nil {
			module.Outcomes = []Outcome{}
		}
		line := &strings.Builder{}
		encoder := json.NewEncoder(line)
		// The name "<main>" stays as it is.
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(module); err != nil {
			return err
		}
		lines = append(lines, strings.TrimSpace(line.String()))
	}
	_, err := io.WriteString(to, "[\n"+strings.Join(lines, ",\n")+"\n]\n")
	return err
}

// ReadModules reads the list that WriteModules wrote. It refuses a list with a fault.
func ReadModules(from io.Reader) ([]Module, error) {
	if err := Parameter("from", from != nil, "nil is not a value for it"); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(from)
	decoder.DisallowUnknownFields()
	var modules []Module
	if err := decoder.Decode(&modules); err != nil {
		return nil, fmt.Errorf("list of modules: %w", err)
	}
	if modules == nil {
		return nil, errors.New("list of modules: null is not a list")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("list of modules: text after the list")
	}
	return modules, checkModules(modules)
}

// checkModules gives the first fault of each module.
func checkModules(modules []Module) error {
	var faults []error
	for index, module := range modules {
		if fault := module.fault(Number(index + 1)); fault != "" {
			faults = append(faults, fmt.Errorf("module %d: %s", index+1, fault))
		}
	}
	return errors.Join(faults...)
}

// fault says what is wrong. The text is empty for a correct module.
func (m Module) fault(number Number) string {
	decisions, hasGap := m.decisions()
	switch {
	case m.Number != number:
		return fmt.Sprintf("its number is %d", m.Number)
	case m.File == "":
		return "the file is empty"
	case m.Name == "":
		return "the name is empty"
	case m.Line < 1:
		return fmt.Sprintf("wrong line %d", m.Line)
	case !m.Language.isKnown():
		return fmt.Sprintf("unknown language %q", m.Language)
	case hasGap:
		return "the numbers of the decisions have a gap"
	case m.Complexity != complexityOf(len(m.Outcomes), decisions):
		return fmt.Sprintf("%d outcomes of %d decisions do not give the complexity %d", len(m.Outcomes), decisions, m.Complexity)
	}
	return ""
}

// decisions gives the number of decisions. Their numbers must be 1, 2, 3, in this order.
func (m Module) decisions() (last int, hasGap bool) {
	for _, outcome := range m.Outcomes {
		if outcome.Decision != last && outcome.Decision != last+1 || outcome.Decision < 1 {
			return last, true
		}
		last = outcome.Decision
	}
	return last, false
}

// complexityOf adds n-1 for each decision with n outcomes.
func complexityOf(outcomes, decisions int) Complexity { return Complexity(outcomes - decisions + 1) }
