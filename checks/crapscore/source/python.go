package source

import (
	"strings"

	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

// pythonReader reads one file of Python. The file python_insert.go has the text that it inserts.
type pythonReader struct {
	file *file
	// visitors has a function for each part with a rule. The function reads the inner parts too.
	visitors map[string]func(n *node, at pythonPlace)
}

// pythonPlace is a place with the parts that only Python needs.
type pythonPlace struct {
	place
	// class is the name of the class, if the code is directly in its body.
	class string
	// isIterable says that the code is in the list of a comprehension. Python forbids ":=" there, also inside "lambda".
	isIterable bool
}

func readPython(input Input) Output {
	parsed := newFile(input, LanguagePython)
	root := parsed.parse(python.Language())
	if root == nil {
		return parsed.output()
	}
	return withMain(input, LanguagePython, func(f *file, main *module) { newPythonReader(f).chunk(root, main) })
}

func newPythonReader(f *file) *pythonReader {
	r := &pythonReader{file: f}
	r.visitors = map[string]func(*node, pythonPlace){
		"assert_statement":         r.assert,
		"block":                    func(n *node, at pythonPlace) { r.block(n, at, "") },
		"boolean_operator":         r.operator,
		"break_statement":          func(n *node, at pythonPlace) { r.file.jump(at.place, n.line, "break") },
		"class_definition":         r.class,
		"comparison_operator":      r.comparison,
		"conditional_expression":   r.choice,
		"continue_statement":       func(n *node, at pythonPlace) { r.file.jump(at.place, n.line, "continue") },
		"dictionary_comprehension": r.comprehension,
		"elif_clause":              r.conditional,
		"exec_statement":           r.syntaxFault,
		"for_statement":            r.loop,
		"format_expression":        r.interpolation,
		"function_definition":      r.function,
		"generator_expression":     r.generator,
		"if_statement":             r.conditional,
		"interpolation":            r.interpolation,
		"lambda":                   r.lambda,
		"list_comprehension":       r.comprehension,
		"match_statement":          r.match,
		"print_statement":          r.syntaxFault,
		"raise_statement":          r.raise,
		"return_statement":         r.leave,
		"set_comprehension":        r.comprehension,
		"try_statement":            r.try,
		"type":                     r.annotation,
		"while_statement":          r.conditional,
	}
	for _, name := range []string{"delete", "expression", "future_import", "global", "import", "import_from", "nonlocal", "pass", "type_alias", "with"} {
		r.visitors[name+"_statement"] = r.inner
	}
	return r
}

// visit reads one part. A statement without a visitor has no rule.
func (r *pythonReader) visit(n *node, at pythonPlace) {
	visitor := r.visitors[n.kind]
	switch {
	case visitor != nil:
		visitor(n, at)
	case strings.HasSuffix(n.kind, "_statement"):
		r.file.refuseUnknown(n.line, strings.TrimSuffix(n.kind, "_statement"))
	default:
		r.inner(n, at)
	}
}

func (r *pythonReader) inner(n *node, at pythonPlace) {
	for _, part := range n.children {
		r.visit(part, at)
	}
}

func (r *pythonReader) syntaxFault(n *node, _ pythonPlace) { r.file.refuse(n.line, SyntaxFault) }

// need refuses a file without a part that the language demands. Then it gives an empty part, so the reader can go on.
func (r *pythonReader) need(outer, part *node) *node {
	if part != nil {
		return part
	}
	r.file.refuse(outer.line, SyntaxFault)
	return &node{start: outer.start, end: outer.start, line: outer.line, parent: outer, content: outer.content}
}

// needAt gives the inner part with this index, without the words and signs.
func (r *pythonReader) needAt(outer *node, index int) *node {
	if all := outer.named(); index < len(all) {
		return all[index]
	}
	return r.need(outer, nil)
}

// chunk reads the code outside each function.
func (r *pythonReader) chunk(root *node, main *module) {
	all := root.named()
	r.statements(all, pythonPlace{place: within(main)})
	first := 0
	if len(all) > 0 && isPythonText(all[0]) {
		first++
	}
	for first < len(all) && all[first].kind == "future_import_statement" {
		first++
	}
	if len(r.file.modules) == 0 || first == len(all) {
		return
	}
	text := "import " + r.file.input.Recorder + " as " + recorder
	if main.exists() {
		text += "; " + main.frame() + " = " + main.enter()
		r.finish(all[len(all)-1], main)
	}
	r.file.start(all[first].start, beforePython(all[first], text))
}

// block reads the statements of a block. The text is a statement for its start.
func (r *pythonReader) block(n *node, at pythonPlace, text string) {
	all := n.named()
	if len(all) == 0 {
		// The grammar accepts a block without a statement, e.g. after a wrong indentation.
		r.file.refuse(n.line, SyntaxFault)
		return
	}
	if text != "" {
		r.file.insert(all[0].start, beforePython(all[0], text))
	}
	r.statements(all, at)
}

func (r *pythonReader) statements(all []*node, at pythonPlace) {
	for index, statement := range all {
		if !isPythonDeclaration(statement, at.class != "") && (index > 0 || !isPythonText(statement)) {
			at.module.use()
		}
		if isPythonCompound(statement) && !startsPythonLine(statement) {
			r.file.refuse(statement.line, SyntaxFault)
		}
		r.visit(statement, at)
	}
}

// isPythonDeclaration says that a statement alone does not make the module <main> exist.
func isPythonDeclaration(statement *node, isInClass bool) bool {
	switch statement.kind {
	case "import_statement", "import_from_statement", "future_import_statement", "function_definition", "class_definition",
		"decorated_definition", "type_alias_statement", "global_statement", "nonlocal_statement":
		return true
	case "pass_statement":
		return isInClass
	case "expression_statement":
		only := statement.children[0]
		// "a: int" only declares a name, and "..." is the body of an empty class.
		return only.kind == "assignment" && only.child("right") == nil || isInClass && only.kind == "ellipsis"
	}
	return false
}

// isPythonText finds the text that documents a file, a class, or a function, if the statement is the first one.
func isPythonText(statement *node) bool {
	if statement.kind != "expression_statement" || len(statement.children) != 1 {
		return false
	}
	only := statement.children[0]
	texts := []*node{only}
	if only.kind == "concatenated_string" {
		texts = only.children
	}
	for _, text := range texts {
		if text.kind != "string" || text.first("interpolation") != nil {
			return false
		}
	}
	return true
}

func (r *pythonReader) class(n *node, at pythonPlace) {
	name, body := r.need(n, n.child("name")), r.need(n, n.child("body"))
	for _, part := range n.children {
		if part != body {
			r.visit(part, at)
		}
	}
	at.class = name.text()
	r.block(body, at, "")
}

func (r *pythonReader) function(n *node, at pythonPlace) {
	name, body := r.need(n, n.child("name")).text(), r.need(n, n.child("body"))
	if at.class != "" {
		name = at.class + "." + name
	}
	in := r.file.module(name, n.line)
	for _, part := range n.children {
		if part != body {
			// Default values belong to the surrounding module.
			r.visit(part, at)
		}
	}
	r.block(body, pythonPlace{place: within(in)}, "")
	if all := body.named(); len(all) > 0 {
		r.frame(all, in)
	}
}

// conditional reads "if", "elif", and "while".
func (r *pythonReader) conditional(n *node, at pythonPlace) {
	r.condition(r.need(n, n.child("condition")), at)
	r.inner(n, at)
}

func (r *pythonReader) condition(n *node, at pythonPlace) {
	separate(r.file, n.start)
	r.file.decide(at.module, r.file.condition(at.place, n.line), n.start, n.end)
}

func (r *pythonReader) choice(n *node, at pythonPlace) {
	r.condition(r.needAt(n, 1), at)
	r.inner(n, at)
}

// operator counts the left part of "and" and "or".
func (r *pythonReader) operator(n *node, at pythonPlace) {
	r.condition(r.need(n, n.child("left")), at)
	r.inner(n, at)
}

func (r *pythonReader) loop(n *node, at pythonPlace) {
	list, body := r.need(n, n.child("right")), r.need(n, n.child("body"))
	entered := r.file.decision(at.place, n.line, outcomeEntered, outcomeNext)
	r.countAfter(at.module, entered, list.start, list.end)
	for _, part := range n.children {
		if part != body {
			r.visit(part, at)
			continue
		}
		r.block(body, at, at.module.hit(entered+1))
	}
}

func (r *pythonReader) assert(n *node, at pythonPlace) {
	condition := r.needAt(n, 0)
	r.condition(condition, at)
	if text := n.named(); !at.isCaught && len(text) > 1 {
		r.file.done(at.module, text[1].start, text[1].end)
	} else if !at.isCaught {
		r.file.insert(condition.end, " or "+at.module.call("done", "False"))
	}
	r.inner(n, at)
}

func (r *pythonReader) leave(n *node, at pythonPlace) {
	r.file.jump(at.place, n.line, "return")
	r.exit(n, at)
}

func (r *pythonReader) raise(n *node, at pythonPlace) {
	r.file.jump(at.place, n.line, "raise")
	if at.isCaught {
		r.inner(n, at)
		return
	}
	r.exit(n, at)
}

// exit completes the path after the evaluation of the last value. For "raise a from b", this is b.
func (r *pythonReader) exit(n *node, at pythonPlace) {
	if values := n.named(); len(values) > 0 {
		last := values[len(values)-1]
		separate(r.file, last.start)
		r.file.done(at.module, last.start, last.end)
	} else {
		r.file.insert(n.start, beforePython(n, at.module.call("done", "")))
	}
	r.inner(n, at)
}

// annotation reads a type. Its evaluation can be later, or never, so it can have no decision.
func (r *pythonReader) annotation(n *node, at pythonPlace) {
	at.noDecision = "decision in an annotation"
	r.inner(n, at)
}

// interpolation reads a value inside a text. For "{a=}", the text has the code itself, so nothing can stand in it.
func (r *pythonReader) interpolation(n *node, at pythonPlace) {
	before := len(r.file.inserted)
	r.inner(n, at)
	if n.first("=") != nil && len(r.file.inserted) > before {
		r.file.refuse(n.line, "decision or function in a text with its own code")
	}
}
