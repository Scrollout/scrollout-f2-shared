package source

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// SyntaxFault is the text of a refusal if the parser cannot read the file.
const SyntaxFault = "syntax fault"

// Input is one file.
type Input struct {
	// Path starts at the root of the repository.
	Path    string
	Content []byte
	// First is the number of the first module of this file. The next modules get the next numbers.
	First Number
	// Recorder is the name of the recorder in the inserted text: a path for an import, or a name.
	Recorder string
	// Scripts are the shell scripts of a YAML file.
	Scripts []Script
}

// Script is one shell script of a YAML file, with its header.
type Script struct {
	Name    string
	Content []byte
}

// Refusal is a place with a construct that has no rule, or that no correct count exists for.
type Refusal struct {
	File      string
	Line      int
	Construct string
}

func (r Refusal) String() string { return fmt.Sprintf("%s:%d: %s", r.File, r.Line, r.Construct) }

// Output is the result for one file. If a construct is refused, it has only the refusals.
type Output struct {
	// Modules are in the order of the code.
	Modules []Module
	// Text is the changed file. It is nil for a language without a recorder.
	Text []byte
	// Refused has all refused constructs of the file, sorted by line.
	Refused []Refusal
}

// reader reads a file of one kind.
type reader func(input Input) Output

// readerOf gives nil for the kind none and for an unknown one.
func readerOf(kind Kind) reader {
	return map[Kind]reader{
		KindGo:         readGo,
		KindPython:     readPython,
		KindTypeScript: readTypeScript,
		KindJavaScript: readJavaScript,
		KindLua:        readLua,
		KindShell:      readShell,
		KindSQL:        readSQL,
		KindMake:       readMake,
		KindDocker:     readDocker,
		KindYAML:       readYAML,
		KindNone:       nil,
	}[kind]
}

// Read reads one file with the reader of its kind. A fault of the file is a refusal, and not an error.
func Read(kind Kind, input Input) (Output, error) {
	read := readerOf(kind)
	if err := Parameter("kind", read != nil, "no reader exists for it"); err != nil {
		return Output{}, err
	}
	if err := Parameter("path", input.Path != "", "set a text"); err != nil {
		return Output{}, err
	}
	if err := Parameter("first", input.First >= 1, "use a number from 1"); err != nil {
		return Output{}, err
	}
	return read(input), nil
}

// The names of the outcomes that more than one language uses.
const (
	outcomeTrue    = "true"
	outcomeFalse   = "false"
	outcomeEntered = "entered"
	outcomeNext    = "next"
	outcomeReached = "reached"
	outcomeUsed    = "used"
	outcomeDefault = "default"
)

// outcomeOfBranch gives the name for one branch of a multiway decision: "case 1" for the first one.
func outcomeOfBranch(index int) string { return "case " + strconv.Itoa(index+1) }

// nameOfMain is the name of the code outside each function.
const nameOfMain = "<main>"

// nameOfEmpty is the name of a module with an empty name in the code, e.g. a method "" of JavaScript.
const nameOfEmpty = "<empty>"

// file collects the modules, the refused constructs, and the inserted text of one file.
type file struct {
	input    Input
	language Language
	modules  []*module
	refused  []Refusal
	inserted []insertion
	// names are the names of the modules. unnamedIn counts the functions without a name of each outer name.
	names     map[string]bool
	unnamedIn map[string]int
}

func newFile(input Input, language Language) *file {
	return &file{input: input, language: language, names: map[string]bool{}, unnamedIn: map[string]int{}}
}

// module is one module during the reading.
type module struct {
	name string
	// wanted is the name in the code, before a number makes it unique. It is empty for a script inside another file.
	wanted string
	line   int
	// language can differ from the one of the file: a function of an awk program is in a shell script.
	language  Language
	position  Number
	outcomes  []Outcome
	decisions int
	marks     int
	isUsed    bool
}

func (f *file) add(name, wanted string, language Language, line int) *module {
	added := &module{name: name, wanted: wanted, line: max(line, 1), language: language, position: f.input.First + Number(len(f.modules))}
	f.modules = append(f.modules, added)
	return added
}

// unique gives a second module with the same name the name "<name>#2". The name of a module never has a line break or a tab.
func (f *file) unique(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	name = cmp.Or(name, nameOfEmpty)
	free := name
	for number := 2; f.names[free]; number++ {
		free = name + "#" + strconv.Itoa(number)
	}
	f.names[free] = true
	return free
}

// module adds a module with a name.
func (f *file) module(name string, line int) *module {
	return f.add(f.unique(name), cmp.Or(name, nameOfEmpty), f.language, line)
}

// unnamed adds a function without a name: "<outer>/1", then "<outer>/2". It counts for each outer name.
func (f *file) unnamed(outer string, line int) *module {
	f.unnamedIn[outer]++
	return f.module(outer+"/"+strconv.Itoa(f.unnamedIn[outer]), line)
}

// script adds a script inside another file. The function output gives it its final name.
func (f *file) script(language Language, line int) *module {
	return f.add("<script>", "", language, line)
}

// outside gives a place for the decisions of code that belongs to no module. It is never in the output, and only its name counts.
func (f *file) outside(name string) *module {
	return &module{name: name, wanted: name, line: 1, language: f.language}
}

// withMain reads the code outside each function as the module <main>. The function walk calls use() of this module for each
// statement that is not a declaration. If no such statement and no decision exists, the module does not exist either.
// Then walk runs a second time, because each other module gets another number.
func withMain(input Input, language Language, walk func(f *file, main *module)) Output {
	f := newFile(input, language)
	main := f.module(nameOfMain, 1)
	walk(f, main)
	if !main.isUsed && main.decisions == 0 {
		f = newFile(input, language)
		walk(f, f.outside(nameOfMain))
	}
	return f.output()
}

// exists says that the module is in the output. Without it, no text for its frame is necessary.
func (m *module) exists() bool { return m.position > 0 }

// use says that the module <main> has a statement of its own.
func (m *module) use() { m.isUsed = true }

// refuse adds a refused construct. The reader goes on after it, so it finds all of them. The same construct counts once for each line.
func (f *file) refuse(line int, construct string) {
	refusal := Refusal{File: f.input.Path, Line: max(line, 1), Construct: construct}
	if !slices.Contains(f.refused, refusal) {
		f.refused = append(f.refused, refusal)
	}
}

func (f *file) refuseUnknown(line int, construct string) { f.refuse(line, construct+" has no rule") }

// decision adds one decision, and gives the column of its first outcome. The next outcomes have the next columns.
func (m *module) decision(outcomes ...string) Column {
	first := Column(len(m.outcomes) + 1)
	m.decisions++
	for _, name := range outcomes {
		m.outcomes = append(m.outcomes, Outcome{Decision: m.decisions, Name: name})
	}
	return first
}

func (m *module) condition() Column { return m.decision(outcomeTrue, outcomeFalse) }

func (m *module) number() Number { return m.position }

// columns is complete only after the walk through the body.
func (m *module) columns() int { return 1 + len(m.outcomes) }

// place says what surrounds a statement. The walk gives a changed copy to the inner statements.
type place struct {
	module *module
	// noDecision is the text of the refusal for a decision at this place. It is empty where a decision is permitted.
	noDecision string
	// isCaught says that a "try" block with a handler is around the statement, so a raised fault is no exit.
	isCaught bool
	// isFinal says that the statement is inside "finally".
	isFinal bool
}

// within gives the place inside a function. Nothing of the outer place continues there.
func within(m *module) place { return place{module: m} }

// inTry gives the place inside a "try" block. Its handler, "else", and "finally" have the place of the complete statement.
func (p place) inTry(hasHandler bool) place {
	p.isCaught = p.isCaught || hasHandler
	return p
}

func (p place) inFinally() place {
	p.isFinal, p.noDecision = true, "decision inside finally"
	return p
}

// decision adds a decision of the code at this place, or refuses it.
func (f *file) decision(at place, line int, outcomes ...string) Column {
	if at.noDecision != "" {
		f.refuse(line, at.noDecision)
	}
	return at.module.decision(outcomes...)
}

func (f *file) condition(at place, line int) Column {
	return f.decision(at, line, outcomeTrue, outcomeFalse)
}

// jump refuses a statement that leaves "finally", e.g. "return". The word is its keyword.
func (f *file) jump(at place, line int, word string) {
	if at.isFinal {
		f.refuse(line, word+" inside finally")
	}
}

// output gives the modules and the changed text, or only the refused constructs.
func (f *file) output() Output {
	if len(f.refused) > 0 {
		slices.SortStableFunc(f.refused, func(a, b Refusal) int { return a.Line - b.Line })
		return Output{Refused: f.refused}
	}
	var output Output
	if f.language.IsMeasured() {
		output.Text = f.text()
	} else {
		f.sortByLine()
	}
	for _, m := range f.modules {
		output.Modules = append(output.Modules, Module{
			Number: m.position, File: f.input.Path, Name: m.name, Line: m.line, Language: m.language,
			Complexity: complexityOf(len(m.outcomes), m.decisions), Outcomes: m.outcomes, Measured: m.language.IsMeasured(),
		})
	}
	return output
}

// sortByLine gives each module of a file without a recorder its number and its final name. A reader can find a here-document before
// a text that stands in front of it, so the order of the calls is not enough. For the same line, the order of the calls counts.
func (f *file) sortByLine() {
	slices.SortStableFunc(f.modules, func(a, b *module) int { return a.line - b.line })
	f.names = map[string]bool{}
	scripts := 0
	for index, m := range f.modules {
		m.position = f.input.First + Number(index)
		if m.wanted == "" {
			scripts++
			m.name = f.unique(fmt.Sprintf("<script %d>", scripts))
			continue
		}
		m.name = f.unique(m.wanted)
	}
}
