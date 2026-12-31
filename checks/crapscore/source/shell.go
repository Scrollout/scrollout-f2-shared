package source

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// shellText is a program inside a file. It keeps the line of the file for each of its lines, because a program in quotes, in a recipe,
// or in a here-document has other characters than the file.
type shellText struct {
	content []byte
	lines   []int
	// hasWords is false if each part of the text comes from a variable or is a space.
	hasWords bool
}

func newShellText(content []byte, line int) *shellText {
	text := &shellText{}
	text.add(content, line, "")
	return text
}

// add adds a part that starts on this line of the file. A backslash before one of the signs is not part of the text.
func (t *shellText) add(raw []byte, line int, signs string) {
	for index := 0; index < len(raw); index++ {
		if raw[index] == '\\' && index+1 < len(raw) && strings.IndexByte(signs, raw[index+1]) >= 0 {
			index++
		}
		t.addByte(raw[index], line)
		if raw[index] == '\n' {
			line++
		}
	}
	t.hasWords = t.hasWords || len(bytes.TrimSpace(raw)) > 0
}

func (t *shellText) addByte(sign byte, line int) {
	if len(t.content) == 0 || t.content[len(t.content)-1] == '\n' {
		t.lines = append(t.lines, line)
	}
	t.content = append(t.content, sign)
}

// addValue adds a word in place of a value that only the running program knows.
func (t *shellText) addValue(word string, line int) {
	for _, sign := range []byte(word) {
		t.addByte(sign, line)
	}
}

// line gives the line of the file. A parser can name a line after the last one.
func (t *shellText) line(number int) int {
	if len(t.lines) == 0 {
		return 1
	}
	return t.lines[min(max(number, 1), len(t.lines))-1]
}

func (t *shellText) String() string { return string(t.content) }

// shellReader reads one shell script with all its functions.
type shellReader struct {
	file *file
	text *shellText
}

func readShell(input Input) Output {
	f, text := newFile(input, LanguageShell), newShellText(input.Content, 1)
	if name := shellFirstLine(text); name != "" && shellFamily(name) != familyShell {
		f.refuse(1, shellOtherProgram+name)
		return f.output()
	}
	tree := f.parseShell(text)
	if tree == nil {
		return f.output()
	}
	return withMain(input, LanguageShell, func(f *file, main *module) {
		for _, statement := range tree.Stmts {
			if _, isFunction := statement.Cmd.(*syntax.FuncDecl); !isFunction {
				main.use()
			}
		}
		syntax.Walk(tree, (&shellReader{f, text}).visit(main))
	})
}

// readShellText adds a script inside another file, with all its functions and inner texts.
func readShellText(into *file, text *shellText) {
	script := into.script(LanguageShell, text.line(1))
	if tree := into.parseShell(text); tree != nil {
		syntax.Walk(tree, (&shellReader{into, text}).visit(script))
	}
}

// parseShell gives nil for a text with a syntax fault, and refuses it.
func (f *file) parseShell(text *shellText) *syntax.File {
	tree, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(bytes.NewReader(text.content), "")
	if err == nil {
		return tree
	}
	line := uint(1)
	if fault, isFound := errors.AsType[syntax.ParseError](err); isFound {
		line = fault.Pos.Line()
	}
	if fault, isFound := errors.AsType[syntax.LangError](err); isFound {
		line = fault.Pos.Line()
	}
	f.refuse(text.line(int(line)), SyntaxFault)
	return nil
}

var shellDecisionWord = regexp.MustCompile(`&&|\|\||(^|[\s;({])(if|while|until|for|case)\s`)

// shellHasDecision says that a text would add a decision, a function, or a refused construct to a script. A text that is only a part of
// a script can have a syntax fault. Then the words of the shell decide.
func shellHasDecision(text string) bool {
	trial := newFile(Input{First: 1}, LanguageShell)
	readShellText(trial, newShellText([]byte(text), 1))
	if len(trial.refused) == 0 {
		return slices.ContainsFunc(trial.modules, func(m *module) bool { return m.decisions > 0 || m.wanted != "" })
	}
	hasOther := slices.ContainsFunc(trial.refused, func(refusal Refusal) bool { return refusal.Construct != SyntaxFault })
	return hasOther || shellDecisionWord.MatchString(text)
}

func (r *shellReader) line(position syntax.Pos) int {
	return r.text.line(int(position.Line()))
}

func (r *shellReader) refuseUnknown(position syntax.Pos, construct string) {
	r.file.refuseUnknown(r.line(position), construct)
}

// visit gives the function that adds each decision to the module. Each type of the parser is here, or in isShellNeutral.
func (r *shellReader) visit(m *module) func(syntax.Node) bool {
	return func(node syntax.Node) bool {
		switch node := node.(type) {
		case nil:
			return false
		case *syntax.FuncDecl:
			r.function(node)
			return false
		case *syntax.Stmt:
			r.statement(node)
		case *syntax.ArrayExpr:
			// A list can be a command, e.g. command=(sh -c "...").
			r.programInWords(r.wordsOf(shellValues(node)))
		case *syntax.LetClause:
			r.let(node)
		case *syntax.ParamExp:
			r.expansion(m, node)
		case *syntax.BinaryCmd, *syntax.BinaryTest, *syntax.BinaryArithm:
			r.operator(m, node)
		default:
			r.branch(m, node)
		}
		return true
	}
}

func (r *shellReader) function(node *syntax.FuncDecl) {
	if node.Name == nil {
		// Only zsh has a function without a name, but the parser accepts it here too.
		r.file.refuse(r.line(node.Position), SyntaxFault)
		return
	}
	inner := r.file.module(node.Name.Value, r.line(node.Position))
	syntax.Walk(node.Body, r.visit(inner))
}

// branch adds the decision of a statement with branches or of a loop.
func (r *shellReader) branch(m *module, node syntax.Node) {
	switch node := node.(type) {
	case *syntax.IfClause:
		// "else" is an IfClause without "then".
		if node.ThenPos.IsValid() {
			_ = m.condition()
		}
	case *syntax.WhileClause:
		_ = m.condition()
	case *syntax.ForClause:
		r.loop(m, node)
	case *syntax.CaseClause:
		_ = m.decision(r.outcomesOf(node)...)
	default:
		if !isShellNeutral(node) {
			r.refuseUnknown(node.Pos(), strings.TrimPrefix(fmt.Sprintf("%T", node), "*syntax."))
		}
	}
}

func (r *shellReader) loop(m *module, node *syntax.ForClause) {
	if node.Select {
		r.refuseUnknown(node.ForPos, "select")
		return
	}
	if loop, hasCondition := node.Loop.(*syntax.CStyleLoop); !hasCondition {
		_ = m.decision(outcomeEntered, outcomeNext)
	} else if loop.Cond != nil {
		_ = m.condition()
	}
}

// outcomesOf gives one outcome for each branch, and the implicit default if no pattern is "*".
func (r *shellReader) outcomesOf(node *syntax.CaseClause) []string {
	var outcomes []string
	hasDefault := false
	for index, item := range node.Items {
		outcomes = append(outcomes, outcomeOfBranch(index))
		hasDefault = hasDefault || slices.ContainsFunc(item.Patterns, func(pattern *syntax.Word) bool {
			return strings.Trim(pattern.Lit(), "*") == "" && pattern.Lit() != ""
		})
		if item.OpPos.IsValid() && item.Op != syntax.Break {
			r.refuseUnknown(item.OpPos, item.Op.String())
		}
	}
	if !hasDefault {
		outcomes = append(outcomes, outcomeDefault)
	}
	return outcomes
}

// isShellNeutral has each type that decides nothing itself. The visit goes on to its inner parts. The types of other shells, e.g.
// RepeatClause of zsh, are not here.
func isShellNeutral(node syntax.Node) bool {
	switch node.(type) {
	case *syntax.File, *syntax.Comment, *syntax.Assign, *syntax.Redirect, *syntax.CallExpr, *syntax.DeclClause, *syntax.ArrayElem,
		// A subshell, a group, a substitution, "time", and "coproc". The decisions inside them belong to the module.
		*syntax.Subshell, *syntax.Block, *syntax.CmdSubst, *syntax.ProcSubst, *syntax.TimeClause, *syntax.CoprocClause,
		// The parts of a loop, of a branch, and of a condition.
		*syntax.WordIter, *syntax.CStyleLoop, *syntax.CaseItem, *syntax.TestClause, *syntax.UnaryTest, *syntax.ParenTest,
		*syntax.ArithmCmd, *syntax.ArithmExp, *syntax.UnaryArithm, *syntax.ParenArithm,
		*syntax.Word, *syntax.Lit, *syntax.SglQuoted, *syntax.DblQuoted, *syntax.ExtGlob, *syntax.BraceExp:
		return true
	}
	return false
}

// operator adds a decision for each operator that can leave out a part.
func (r *shellReader) operator(m *module, node syntax.Node) {
	position, sign := syntax.Pos{}, ""
	switch node := node.(type) {
	case *syntax.BinaryCmd:
		position, sign = node.OpPos, node.Op.String()
		if node.Op == syntax.Pipe || node.Op == syntax.PipeAll {
			r.pipe(node)
		}
	case *syntax.BinaryTest:
		position, sign = node.OpPos, node.Op.String()
	case *syntax.BinaryArithm:
		position, sign = node.OpPos, node.Op.String()
	default:
	}
	switch sign {
	case "&&", "||", "?":
		_ = m.condition()
	case "^^", "&&=", "||=", "^^=":
		r.refuseUnknown(position, sign)
	default:
	}
}

// expansion adds the decision of a default value. An empty value leaves out nothing, but "?" can end the script.
func (r *shellReader) expansion(m *module, node *syntax.ParamExp) {
	if node.Exp == nil {
		return
	}
	value := ""
	if node.Exp.Word != nil {
		value = r.textOf(node.Exp.Word, shellValue).String()
	}
	switch node.Exp.Op { //nolint:exhaustive // The default refuses each other operator.
	case syntax.ErrorUnset, syntax.ErrorUnsetOrNull:
		_ = m.decision(outcomeUsed, outcomeReached)
	case syntax.AlternateUnset, syntax.AlternateUnsetOrNull, syntax.DefaultUnset, syntax.DefaultUnsetOrNull,
		syntax.AssignUnset, syntax.AssignUnsetOrNull:
		if value != "" {
			_ = m.decision(outcomeUsed, outcomeReached)
		}
	case syntax.OtherParamOps:
		// It runs the commands inside the value.
		if value == "P" {
			r.refuseUnknown(node.Pos(), "@P")
		}
	case syntax.RemSmallSuffix, syntax.RemLargeSuffix, syntax.RemSmallPrefix, syntax.RemLargePrefix,
		syntax.UpperFirst, syntax.UpperAll, syntax.LowerFirst, syntax.LowerAll:
	default:
		r.refuseUnknown(node.Pos(), node.Exp.Op.String())
	}
}

// let refuses an expression in quotes with a decision, because the parser sees only a word.
func (r *shellReader) let(node *syntax.LetClause) {
	for _, expression := range node.Exprs {
		word, isWord := expression.(*syntax.Word)
		if isWord && regexp.MustCompile(`&&|\|\||\?`).MatchString(r.textOf(word, shellValue).String()) {
			r.refuseUnknown(word.Pos(), "expression in quotes for let")
		}
	}
}

// The words in place of a value that only the running program knows. After "$" in awk, only a number is correct.
const (
	shellValue = "x"
	awkValue   = "1"
)

// shellAnySign has each sign that a backslash outside of quotes protects. A backslash at the end of a line is not in the tree.
const shellAnySign = " \t!\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~"

// shellWord is one word of a command.
type shellWord struct {
	node *syntax.Word
	// value has no quotes. name is the name of a program, without its folder. It is empty for a word with a space.
	value, name string
	isQuoted    bool
	line        int
}

func (r *shellReader) wordsOf(nodes []*syntax.Word) []shellWord {
	words := make([]shellWord, 0, len(nodes))
	for _, node := range nodes {
		word := shellWord{node: node, value: r.textOf(node, shellValue).String(), line: r.line(node.Pos())}
		word.isQuoted = slices.ContainsFunc(node.Parts, func(part syntax.WordPart) bool {
			_, isLiteral := part.(*syntax.Lit)
			return !isLiteral
		})
		word.name = shellVariable(node)
		if word.name == "" && !strings.ContainsAny(word.value, " \t\n") {
			word.name = path.Base(strings.TrimPrefix(word.value, "--entrypoint="))
		}
		words = append(words, word)
	}
	return words
}

// shellValues gives the words of a list.
func shellValues(list *syntax.ArrayExpr) []*syntax.Word {
	var values []*syntax.Word
	for _, element := range list.Elems {
		if element.Value != nil {
			values = append(values, element.Value)
		}
	}
	return values
}

// shellVariable gives the name of the variable, if the word is only a variable. "$PYTHON" and "${SHELL}" are programs too.
func shellVariable(word *syntax.Word) string {
	parts := word.Parts
	if quoted, isQuoted := parts[0].(*syntax.DblQuoted); isQuoted && len(parts) == 1 {
		parts = quoted.Parts
	}
	if len(parts) != 1 {
		return ""
	}
	value, isVariable := parts[0].(*syntax.ParamExp)
	if !isVariable || value.Param == nil || value.Index != nil || value.Exp != nil {
		return ""
	}
	return strings.ToLower(value.Param.Value)
}

// textOf gives the text of a word without its quotes. The value stands for each part that only the running program knows.
func (r *shellReader) textOf(word *syntax.Word, value string) *shellText {
	text := &shellText{}
	r.addParts(text, word.Parts, shellAnySign, value)
	return text
}

// hereDocument gives the text of a here-document. Without quotes around its last word, a backslash has a meaning.
func (r *shellReader) hereDocument(redirect *syntax.Redirect, value string) *shellText {
	text, signs := &shellText{}, ""
	if last := redirect.Word.Lit(); last != "" && !strings.Contains(last, `\`) {
		signs = "$`\\"
	}
	r.addParts(text, redirect.Hdoc.Parts, signs, value)
	return text
}

func (r *shellReader) addParts(text *shellText, parts []syntax.WordPart, signs, value string) {
	for _, part := range parts {
		line := r.line(part.Pos())
		switch part := part.(type) {
		case *syntax.Lit:
			text.add([]byte(part.Value), line, signs)
		case *syntax.SglQuoted:
			if part.Dollar {
				decoded := strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\t`, "\t", `\'`, "'", `\"`, `"`).Replace(part.Value)
				text.add([]byte(decoded), line, "")
				continue
			}
			text.add([]byte(part.Value), line, "")
		case *syntax.DblQuoted:
			r.addParts(text, part.Parts, "$`\"\\", value)
		default:
			text.addValue(value, line)
		}
	}
}

// shellFirstLine gives the program that the first line names with "#!", e.g. "bash" for "#!/usr/bin/env bash". Without one, it is empty.
func shellFirstLine(text *shellText) string {
	line, _, _ := bytes.Cut(bytes.TrimLeft(text.content, "\t"), []byte("\n"))
	names, isFound := bytes.CutPrefix(line, []byte("#!"))
	if !isFound {
		return ""
	}
	for name := range strings.FieldsSeq(string(names)) {
		name = path.Base(name)
		if name != "env" && name != "busybox" && !strings.HasPrefix(name, "-") && !strings.Contains(name, "=") {
			return name
		}
	}
	return ""
}

// family says what a program does with a text.
type shellFamilyName int

const (
	familyNone shellFamilyName = iota
	familyShell
	familyAwk
	familyJq
	familyOther
)

// shellOtherProgram is the text of a refusal. The name of the program follows.
const shellOtherProgram = "program text for another interpreter: "

func shellFamily(name string) shellFamilyName {
	switch shellPlainName(name) {
	case "sh", "bash", "dash", "ash", "rbash", "ksh", "mksh", "shell":
		return familyShell
	case "awk", "gawk", "mawk", "nawk", "original-awk", "goawk":
		return familyAwk
	case "jq", "gojq", "jaq", "yq":
		return familyJq
	}
	if _, isKnown := shellInterpreters()[shellPlainName(name)]; isKnown {
		return familyOther
	}
	return familyNone
}

// shellPlainName leaves out the version, e.g. of "python3.13".
func shellPlainName(name string) string {
	return strings.TrimRight(strings.ToLower(name), ".0123456789")
}

// shellInterpreter has the options of a program with an own language.
type shellInterpreter struct {
	// text has the letters of the options before a program text, e.g. "c" for "python -c". takes has the ones with another value.
	text, takes string
	// long has long options and commands before a program text. longTakes has long options with another value.
	long, longTakes []string
	// module is a letter that names the program in another way, e.g. "m" for "python -m".
	module string
}

func shellInterpreters() map[string]shellInterpreter {
	javaScript := shellInterpreter{
		text: "ep", takes: "rC", long: []string{"--eval", "--print"}, longTakes: []string{"--import", "--require", "--loader", "--conditions"},
	}
	python := shellInterpreter{text: "c", takes: "WX", module: "m"}
	otherShell := shellInterpreter{text: "c", takes: "o"}
	evaluates := shellInterpreter{text: "e", long: []string{"--eval", "eval", "EVAL"}, takes: "hpnau"}
	return map[string]shellInterpreter{
		"python": python, "pypy": python,
		"node": javaScript, "nodejs": javaScript, "bun": javaScript, "tsx": javaScript, "ts-node": javaScript, "deno": evaluates,
		"perl": {text: "eE", takes: "MmIixFdDCV"},
		"ruby": {text: "e", takes: "rIiFCExKTW"},
		"php":  {text: "rBRE", takes: "dczS", module: "f"},
		"lua":  {text: "e", takes: "l"}, "luajit": {text: "e", takes: "l"},
		"zsh": otherShell, "fish": otherShell, "csh": otherShell, "tcsh": otherShell, "nu": otherShell,
		"pwsh": {long: []string{"-c", "-Command"}}, "powershell": {long: []string{"-c", "-Command"}},
		"tclsh": {}, "expect": {text: "c", takes: "f"}, "bc": {}, "dc": {text: "e"},
		"julia": {text: "eE"}, "rscript": {text: "e"}, "osascript": {text: "e", takes: "l"}, "groovy": {text: "e"}, "elixir": evaluates,
		"guile": {text: "ce", takes: "Ll"}, "racket": {text: "e"}, "scala": {text: "e"}, "clojure": {text: "e"}, "gnuplot": {text: "e"},
		"octave": evaluates, "emacs": evaluates, "mongosh": evaluates, "mongo": evaluates, "redis-cli": evaluates, "valkey-cli": evaluates,
	}
}

// statement finds the program texts of one command, in its words and in its here-documents.
func (r *shellReader) statement(node *syntax.Stmt) {
	var words []shellWord
	if call, isCall := node.Cmd.(*syntax.CallExpr); isCall && len(call.Args) > 0 {
		words = r.wordsOf(call.Args)
		r.command(words)
	}
	for _, redirect := range node.Redirs {
		r.redirect(words, redirect)
	}
}

func (r *shellReader) command(words []shellWord) {
	for len(words) > 1 && slices.Contains([]string{"command", "builtin"}, words[0].value) {
		words = words[1:]
	}
	r.firstLines(words)
	switch words[0].value {
	case "eval":
		r.file.refuseUnknown(words[0].line, "eval")
	case "alias":
		if slices.ContainsFunc(words, func(word shellWord) bool { return strings.Contains(word.value, "=") }) {
			r.file.refuseUnknown(words[0].line, "alias")
		}
	case "trap":
		r.trap(words[1:])
	case "echo", "printf":
	default:
		if parts, isTest := shellTest(words); isTest {
			r.test(parts)
			return
		}
		r.textForRemote(words)
		r.generatedProgram(words)
		r.programInWords(words)
	}
}

// firstLines refuses a complete program with "#!" as a word of a command. Only a here-document has a rule.
func (r *shellReader) firstLines(words []shellWord) {
	for _, word := range words {
		text := strings.TrimSpace(word.value)
		if strings.HasPrefix(text, "#!") && (strings.Contains(text, "\n") || strings.Contains(strings.TrimSuffix(text, `\n`), `\n`)) {
			r.file.refuseUnknown(word.line, "program text outside a here-document")
		}
	}
}

// trap adds the text of "trap" as a script. An empty text, "-", an option, and a number are none.
func (r *shellReader) trap(words []shellWord) {
	if len(words) > 0 && words[0].value == "--" {
		words = words[1:]
	}
	if len(words) < 2 || strings.HasPrefix(words[0].value, "-") || strings.Trim(words[0].value, "0123456789") == "" {
		return
	}
	r.addProgram("sh", r.textOf(words[0].node, shellValue))
}

// shellStarts has programs that start another one. Their words can have a complete command.
func shellStarts(name string) bool {
	return slices.Contains([]string{
		"env", "sudo", "exec", "time", "timeout", "nohup", "nice", "xargs", "docker", "podman", "kubectl", "ssh", "busybox", "chroot",
	}, name)
}

// shellTest gives the words inside "[ ]" or after "test".
func shellTest(words []shellWord) ([]shellWord, bool) {
	last := len(words) - 1
	for index, word := range words {
		if word.value == "[" && last > index && words[last].value == "]" {
			return words[index+1 : last], true
		}
		if word.value == "test" && (index == 0 || shellStarts(words[0].name)) {
			return words[index+1:], true
		}
	}
	return nil, false
}

var (
	shellComparison = regexp.MustCompile(`^(=|==|!=|=~|<|>|-(eq|ne|lt|le|gt|ge|nt|ot|ef))$`)
	shellFileTest   = regexp.MustCompile(`^-[a-zA-Z]$`)
)

// test refuses "-a" and "-o" between two conditions. The same words can also be a value, or a test of a file or of an option.
func (r *shellReader) test(words []shellWord) {
	isStart := true
	for index := 0; index < len(words); index++ {
		value := words[index].value
		switch {
		case isStart:
			isStart = value == "!" || value == "("
			index += shellFileTestValues(words[index:])
		case value == "-a" || value == "-o":
			r.file.refuse(words[index].line, value+" inside [ ]")
			isStart = true
		case shellComparison.MatchString(value):
			index++
		default:
		}
	}
}

// shellFileTestValues is 1 if a condition starts with a test such as "-f", because the next word is then its value.
func shellFileTestValues(words []shellWord) int {
	if shellFileTest.MatchString(words[0].value) && len(words) > 1 && !shellComparison.MatchString(words[1].value) {
		return 1
	}
	return 0
}

// textForRemote refuses a text with a decision that a program gives to a shell, without the name of a shell.
func (r *shellReader) textForRemote(words []shellWord) {
	if !isShellRemote(words) {
		return
	}
	for _, word := range words[1:] {
		if word.isQuoted && shellHasDecision(word.value) {
			r.file.refuseUnknown(word.line, "text for "+words[0].name)
		}
	}
}

func isShellRemote(words []shellWord) bool {
	return len(words) > 0 && slices.Contains([]string{"ssh", "watch", "parallel"}, words[0].name)
}

// programInWords adds or refuses the first program text in the words of a command.
func (r *shellReader) programInWords(words []shellWord) {
	for index := range words {
		if r.programOfWord(words, index) {
			return
		}
	}
}

// programOfWord adds or refuses the program text for one word, if this word is the name of an interpreter.
func (r *shellReader) programOfWord(words []shellWord, index int) bool {
	word, rest := words[index], words[index+1:]
	switch shellFamily(word.name) {
	case familyShell:
		return r.programAfter(word.name, rest, shellCommandText(rest))
	case familyAwk:
		return r.awkPrograms(rest, index == 0)
	case familyJq:
		r.filter(rest)
	case familyOther:
		place, _ := shellInterpreters()[shellPlainName(word.name)].find(rest, isShellEntry(words, index))
		return r.programAfter(word.name, rest, place)
	case familyNone:
		if slices.Contains([]string{"su", "runuser", "script", "flock"}, word.name) {
			return r.programAfter("sh", rest, shellCommandText(rest))
		}
		r.database(word, rest)
	default:
	}
	return false
}

// isShellEntry says that a word is the program of a container. The name of the image then stands between its name and its options.
func isShellEntry(words []shellWord, index int) bool {
	return strings.HasPrefix(words[index].value, "--entrypoint=") || index > 0 && words[index-1].value == "--entrypoint"
}

func (r *shellReader) programAfter(name string, words []shellWord, index int) bool {
	if index < 0 || index >= len(words) {
		return false
	}
	r.addProgram(name, r.textOf(words[index].node, shellValue))
	return true
}

// addProgram adds a text as a script, or refuses it. A text that is only a variable is not in this file.
func (r *shellReader) addProgram(name string, text *shellText) {
	if !text.hasWords {
		return
	}
	switch shellFamily(name) {
	case familyShell:
		readShellText(r.file, text)
	case familyAwk:
		readAwkText(r.file, text)
	case familyNone, familyJq, familyOther:
		r.file.refuse(text.line(1), shellOtherProgram+name)
	default:
	}
}

var (
	shellTextOption = regexp.MustCompile(`^-[a-zA-Z]*c[a-zA-Z]*$`)
	shellOption     = regexp.MustCompile(`^[-+][a-zA-Z]+$`)
)

// shellCommandText gives the index of the text for "sh -c", or -1. The options can also stand after "-c", and "o" takes a value.
func shellCommandText(words []shellWord) int {
	start := slices.IndexFunc(words, func(word shellWord) bool {
		return shellTextOption.MatchString(word.value) || word.value == "--command"
	})
	if start < 0 {
		return -1
	}
	for index := start; index < len(words); index++ {
		value := words[index].value
		if !strings.HasPrefix(value, "-") && !shellOption.MatchString(value) {
			return index
		}
		index += shellOptionValues(value)
	}
	return -1
}

// shellOptionValues gives the number of words that belong to an option of a shell.
func shellOptionValues(option string) int {
	if shellOption.MatchString(option) {
		return strings.Count(strings.ToLower(option), "o")
	}
	if option == "--rcfile" || option == "--init-file" {
		return 1
	}
	return 0
}

// find gives the index of the program text, or -1. An option can also have the text in the same word.
// The second value says that the program reads its text from the standard input.
func (i shellInterpreter) find(words []shellWord, isEntry bool) (int, bool) {
	for index := 0; index < len(words); index++ {
		option := i.option(words[index].value)
		switch {
		case isShellInput(words[index].value):
			return -1, true
		case option.kind == optionText:
			return index + option.values, false
		case option.kind == optionModule || option.kind == optionNone && !isEntry:
			return -1, false
		default:
			index += option.values
		}
	}
	return -1, true
}

type shellOptionKind int

const (
	// optionNone is a word that is not an option.
	optionNone shellOptionKind = iota
	optionPlain
	optionText
	// optionModule names a file or a module with the program.
	optionModule
)

// shellOptionWord is one option. Its value stands so many words later. The number is 0 if it stands in the same word, or if there is none.
type shellOptionWord struct {
	kind   shellOptionKind
	values int
}

func (i shellInterpreter) option(value string) shellOptionWord {
	name, _, hasText := strings.Cut(value, "=")
	switch {
	case slices.Contains(i.long, name) && hasText:
		return shellOptionWord{optionText, 0}
	case slices.Contains(i.long, value):
		return shellOptionWord{optionText, 1}
	case slices.Contains(i.longTakes, value):
		return shellOptionWord{optionPlain, 1}
	case strings.HasPrefix(value, "--"):
		return shellOptionWord{optionPlain, 0}
	case strings.HasPrefix(value, "-"):
		return i.letters(value[1:])
	default:
		return shellOptionWord{optionNone, 0}
	}
}

// letters reads several short options in one word. The first important one decides.
func (i shellInterpreter) letters(letters string) shellOptionWord {
	for index, letter := range letters {
		rest := letters[index+1:]
		switch {
		case strings.ContainsRune(i.text, letter):
			// Another letter of this kind is an option too, e.g. "node -pe".
			return shellOptionWord{optionText, furtherWord(strings.TrimLeft(rest, i.text))}
		case strings.ContainsRune(i.module, letter):
			return shellOptionWord{optionModule, 0}
		case strings.ContainsRune(i.takes, letter):
			return shellOptionWord{optionPlain, furtherWord(rest)}
		default:
		}
	}
	return shellOptionWord{optionPlain, 0}
}

// furtherWord is 1 if the value of an option is the next word, because its own word has nothing after the letter.
func furtherWord(rest string) int {
	if rest == "" {
		return 1
	}
	return 0
}

// awkPrograms adds each program text of awk. A name that is only an argument, e.g. of "command -v", has no text in quotes.
func (r *shellReader) awkPrograms(words []shellWord, isFirst bool) bool {
	hasFile := false
	index := 0
	for ; index < len(words); index++ {
		option := awkOption(words[index].value)
		if option.kind == optionNone {
			break
		}
		hasFile = hasFile || option.kind != optionPlain
		if option.kind == optionText {
			r.awkText(words[index:], option.values)
		}
		index += option.values
	}
	if hasFile || index >= len(words) || !isFirst && !words[index].isQuoted {
		return hasFile
	}
	r.addProgram("awk", r.textOf(words[index].node, awkValue))
	return true
}

func (r *shellReader) awkText(words []shellWord, values int) {
	if values == 0 {
		r.file.refuseUnknown(words[0].line, "--source=")
	} else if values < len(words) {
		r.addProgram("awk", r.textOf(words[values].node, awkValue))
	}
}

var awkFileOption = regexp.MustCompile(`^(-f|-E|--file)`)

func awkOption(word string) shellOptionWord {
	switch {
	case word == "-e" || word == "--source":
		return shellOptionWord{optionText, 1}
	case strings.HasPrefix(word, "--source="):
		return shellOptionWord{optionText, 0}
	case awkFileOption.MatchString(word):
		return shellOptionWord{optionModule, furtherWord(awkFileOption.ReplaceAllString(word, ""))}
	case slices.Contains([]string{"-F", "-v", "-i", "-l", "--field-separator", "--assign", "--include", "--load"}, word):
		return shellOptionWord{optionPlain, 1}
	case strings.HasPrefix(word, "-") && len(word) > 1:
		return shellOptionWord{optionPlain, 0}
	default:
		return shellOptionWord{optionNone, 0}
	}
}

// filter refuses a function in a program of jq. The words after an option such as "--arg" are data.
func (r *shellReader) filter(words []shellWord) {
	for index := 0; index < len(words); index++ {
		switch words[index].value {
		case "--arg", "--argjson", "--slurpfile", "--rawfile":
			index += 2
		default:
			if jqFunction.MatchString(jqWithoutTexts(words[index].value)) {
				r.file.refuse(words[index].line, "def in jq")
			}
		}
	}
}

var (
	jqFunction = regexp.MustCompile(`(^|[^.$@\w])def\s`)
	jqComment  = regexp.MustCompile(`#[^\n]*`)
)

// jqWithoutTexts leaves out the texts in quotes and the comments. A text can have a program of its own in "\( )".
func jqWithoutTexts(program string) string {
	code := &strings.Builder{}
	// open has the number of open parentheses of each program inside a text.
	var open []int
	isText := false
	for index := 0; index < len(program); index++ {
		sign := program[index]
		switch {
		case isText && sign == '\\':
			index++
			if index < len(program) && program[index] == '(' {
				open, isText = append(open, 0), false
				_ = code.WriteByte(' ')
			}
		case sign == '"':
			isText = !isText
		case isText:
		case jqEndsProgram(open, sign):
			open, isText = open[:len(open)-1], true
		default:
			jqCount(open, sign)
			_ = code.WriteByte(sign)
		}
	}
	return jqComment.ReplaceAllString(code.String(), "")
}

// jqEndsProgram says that a parenthesis closes the program inside a text.
func jqEndsProgram(open []int, sign byte) bool {
	return sign == ')' && len(open) > 0 && open[len(open)-1] == 0
}

func jqCount(open []int, sign byte) {
	if last := len(open) - 1; last >= 0 {
		open[last] += strings.Count(string(sign), "(") - strings.Count(string(sign), ")")
	}
}

// databaseModule finds a function, a procedure, or a block in a text for psql. It is a module, and only a file with SQL can have one.
var databaseModule = regexp.MustCompile(`(?i)\b(do\s+(language\b|\$|')|create\s+(or\s+replace\s+)?(function|procedure)\b)`)

func (r *shellReader) database(program shellWord, words []shellWord) {
	for _, word := range words {
		if program.name == "psql" && databaseModule.MatchString(word.value) {
			r.file.refuse(word.line, shellOtherProgram+program.name)
		}
	}
}

// redirect adds or refuses the program text of a here-document, and of a here-string.
func (r *shellReader) redirect(words []shellWord, redirect *syntax.Redirect) {
	name := programOfInput(words)
	switch redirect.Op {
	case syntax.Hdoc, syntax.DashHdoc:
		if redirect.Hdoc != nil {
			r.hereDocumentFor(words, name, redirect)
		}
	case syntax.WordHdoc:
		if text := r.textOf(redirect.Word, awkValue); shellFamily(name) == familyShell {
			r.file.refuseUnknown(r.line(redirect.OpPos), "here-string for a shell")
		} else if name != "" {
			r.addProgram(name, text)
		}
	case syntax.RdrOut, syntax.AppOut, syntax.RdrIn, syntax.RdrInOut, syntax.DplIn, syntax.DplOut, syntax.RdrClob, syntax.AppClob,
		syntax.RdrAll, syntax.RdrAllClob, syntax.AppAll, syntax.AppAllClob:
	default:
		r.refuseUnknown(redirect.OpPos, redirect.Op.String())
	}
}

func (r *shellReader) hereDocumentFor(words []shellWord, name string, redirect *syntax.Redirect) {
	text := r.hereDocument(redirect, shellValue)
	name = cmp.Or(shellFirstLine(text), name)
	switch {
	case name != "" && shellFamily(name) == familyAwk:
		r.addProgram(name, r.hereDocument(redirect, awkValue))
	case name != "":
		r.addProgram(name, text)
	case isShellRemote(words) && shellHasDecision(text.String()):
		r.file.refuseUnknown(text.line(1), "text for "+words[0].name)
	case slices.ContainsFunc(words, func(word shellWord) bool { return word.name == "psql" }) && databaseModule.Match(text.content):
		r.file.refuse(text.line(1), shellOtherProgram+"psql")
	default:
	}
}

// programOfInput gives the name of the program that reads its text from the standard input. Without one, it is empty.
func programOfInput(words []shellWord) string {
	if len(words) > 1 && (words[0].value == "." || words[0].value == "source") && isShellInput(words[1].value) {
		return "sh"
	}
	if len(words) > 0 && isBuildFromInput(words) {
		return words[0].name
	}
	for index, word := range words {
		if readsProgram(words, index) {
			return word.name
		}
	}
	return ""
}

// readsProgram says that a word is the name of an interpreter, and that it reads its program from the standard input.
func readsProgram(words []shellWord, index int) bool {
	word, rest := words[index], words[index+1:]
	switch shellFamily(word.name) { //nolint:exhaustive // No other family reads a program.
	case familyShell:
		return shellReadsInput(rest, isShellEntry(words, index))
	case familyAwk:
		return slices.ContainsFunc(rest, func(word shellWord) bool { return isShellInput(strings.TrimPrefix(word.value, "-f")) })
	case familyOther:
		_, isFound := shellInterpreters()[shellPlainName(word.name)].find(rest, isShellEntry(words, index))
		return isFound
	default:
	}
	return false
}

func isShellInput(value string) bool { return value == "-" || value == "/dev/stdin" }

// isBuildFromInput finds a Makefile or a Dockerfile in the standard input, because each of them has scripts.
func isBuildFromInput(words []shellWord) bool {
	values := make([]string, 0, len(words))
	for _, word := range words {
		values = append(values, word.value)
	}
	isBuild := slices.Contains([]string{"docker", "podman", "buildah"}, words[0].name) && slices.Contains(values, "build")
	return (isBuild || words[0].name == "make") && slices.ContainsFunc(values, func(value string) bool {
		return isShellInput(strings.TrimPrefix(value, "-f")) || value == "--file=-"
	})
}

var shellInputOption = regexp.MustCompile(`^[-+][a-zA-Z]*s[a-zA-Z]*$`)

// shellReadsInput says that a shell reads its script from the standard input: only options follow its name, or one of them is "s".
func shellReadsInput(words []shellWord, isEntry bool) bool {
	for index := 0; index < len(words); index++ {
		value := words[index].value
		switch {
		case isShellInput(value) || shellInputOption.MatchString(value):
			return true
		case shellTextOption.MatchString(value):
			return false
		case strings.HasPrefix(value, "-") || shellOption.MatchString(value):
			index += shellOptionValues(value)
		case !isEntry:
			return false
		default:
		}
	}
	return true
}

// pipe refuses a program text in a pipe, e.g. of "echo", because no rule names it. The output of another program is not in this file.
func (r *shellReader) pipe(node *syntax.BinaryCmd) {
	call, isCall := node.Y.Cmd.(*syntax.CallExpr)
	if !isCall || len(call.Args) == 0 {
		return
	}
	words := r.wordsOf(call.Args)
	name := programOfInput(words)
	if isShellRemote(words) {
		name = words[0].name
	}
	if name != "" && r.writesText(node.X) {
		r.refuseGenerated(r.line(node.Y.Pos()), name)
	}
}

func (r *shellReader) refuseGenerated(line int, name string) {
	if shellFamily(name) == familyOther {
		r.file.refuse(line, shellOtherProgram+name)
		return
	}
	r.file.refuseUnknown(line, "program text from another command for "+name)
}

// generatedProgram refuses a program text in "<( )" for a program that reads it as a file.
func (r *shellReader) generatedProgram(words []shellWord) {
	for index, word := range words {
		isFile := index == 0 && (word.value == "." || word.value == "source")
		if family := shellFamily(word.name); !isFile && (family == familyNone || family == familyJq) {
			continue
		}
		r.generatedFiles(word.value, words[index+1:])
		return
	}
}

func (r *shellReader) generatedFiles(name string, arguments []shellWord) {
	for _, argument := range arguments {
		substitution, isFound := argument.node.Parts[0].(*syntax.ProcSubst)
		if isFound && substitution.Op == syntax.CmdIn && r.writesText(substitution) {
			r.refuseGenerated(argument.line, name)
		}
	}
}

// shellFormat has the signs of printf without a meaning for a program.
var shellFormat = regexp.MustCompile(`%[a-zA-Z]|\\[a-z]`)

// writesText says that a command writes a text that is in this file: with a here-document, a here-string, "echo", or "printf".
func (r *shellReader) writesText(command syntax.Node) bool {
	isFound := false
	syntax.Walk(command, func(node syntax.Node) bool {
		switch node := node.(type) {
		case *syntax.Redirect:
			isFound = isFound || node.Hdoc != nil || node.Op == syntax.WordHdoc && r.textOf(node.Word, "").hasWords
		case *syntax.CallExpr:
			isFound = isFound || r.printsText(node)
		default:
		}
		return true
	})
	return isFound
}

func (r *shellReader) printsText(call *syntax.CallExpr) bool {
	if len(call.Args) == 0 || !slices.Contains([]string{"echo", "printf"}, call.Args[0].Lit()) {
		return false
	}
	return slices.ContainsFunc(call.Args[1:], func(word *syntax.Word) bool {
		text := shellFormat.ReplaceAllString(r.textOf(word, "").String(), "")
		return strings.TrimSpace(text) != "" && !shellOption.MatchString(text)
	})
}
