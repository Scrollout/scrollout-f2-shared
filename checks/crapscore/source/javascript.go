package source

import (
	"cmp"
	"slices"
	"strings"
	"unsafe"

	javascript "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
	typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

func readTypeScript(input Input) Output {
	return readScriptFile(input, LanguageTypeScript, typescript.LanguageTypescript())
}

func readJavaScript(input Input) Output {
	return readScriptFile(input, LanguageJavaScript, javascript.Language())
}

func readScriptFile(input Input, language Language, grammar unsafe.Pointer) Output {
	parsed := newFile(input, language)
	root := parsed.parse(grammar)
	if root == nil {
		return parsed.output()
	}
	return withMain(input, language, func(f *file, main *module) { newJavaScriptReader(f).program(root, main) })
}

// javaScriptPlace is the place of a part of TypeScript or JavaScript.
type javaScriptPlace struct {
	place
	// isEarly says that the frame does not exist yet, because the part is in the list of the parameters.
	isEarly bool
	// handler is the variable with the counts from the start of the "try" block. It is set only in the parameter of "catch".
	handler string
	// defaults collects the decision of each default value inside a pattern. It is nil outside a pattern.
	defaults *[]Column
}

// javaScriptReader reads one file of TypeScript or JavaScript. A kind without an entry in visits only has inner parts.
type javaScriptReader struct {
	*file
	visits map[string]func(n *node, at javaScriptPlace)
	// variables are the names of the further variables of each frame.
	variables map[*module][]string
	// next is the text for the outcome of a "?.". It counts that the code reaches the next "?." of the same chain.
	next map[*node]string
}

func newJavaScriptReader(f *file) *javaScriptReader {
	r := &javaScriptReader{file: f, variables: map[*module][]string{}, next: map[*node]string{}}
	r.visits = map[string]func(*node, javaScriptPlace){
		"function_declaration": r.function, "function_expression": r.function, "arrow_function": r.function,
		"generator_function_declaration": r.function, "generator_function": r.function, "method_definition": r.function,
		"field_definition": r.classField, "public_field_definition": r.classField,
		"if_statement": r.conditional, "while_statement": r.conditional, "do_statement": r.conditional,
		"for_statement": r.conditional, "ternary_expression": r.conditional,
		"for_in_statement": r.loopOverList, "switch_statement": r.multiway, "try_statement": r.try,
		"return_statement": r.returned, "throw_statement": r.thrown,
		"break_statement":    func(n *node, at javaScriptPlace) { r.jump(at.place, n.line, "break") },
		"continue_statement": func(n *node, at javaScriptPlace) { r.jump(at.place, n.line, "continue") },
		"binary_expression":  r.operator, "augmented_assignment_expression": r.assignmentWithDecision,
		"assignment_expression": r.assignment, "variable_declarator": r.declarator,
		"assignment_pattern": r.defaultValue, "object_assignment_pattern": r.defaultValue,
		"required_parameter": r.defaultValue, "optional_parameter": r.defaultValue,
		"member_expression": r.chain, "subscript_expression": r.chain, "call_expression": r.chain,
		"expression_statement": r.expressionStatement,
		"class_static_block":   func(n *node, _ javaScriptPlace) { r.refuse(n.line, "static block of a class") },
		"using_declaration":    func(n *node, _ javaScriptPlace) { r.refuseUnknown(n.line, "using") },
		"with_statement":       func(n *node, _ javaScriptPlace) { r.refuseUnknown(n.line, "with") },
	}
	for _, kind := range []string{
		"interface_declaration", "type_alias_declaration", "ambient_declaration", "function_signature", "method_signature",
		"abstract_method_signature", "type_annotation", "type_arguments", "type_parameters", "implements_clause",
	} {
		r.visits[kind] = func(*node, javaScriptPlace) {}
	}
	return r
}

func (r *javaScriptReader) visit(n *node, at javaScriptPlace) {
	if visit, isKnown := r.visits[n.kind]; isKnown {
		visit(n, at)
		return
	}
	r.visitInner(n, at)
}

func (r *javaScriptReader) visitInner(n *node, at javaScriptPlace) {
	for _, inner := range n.children {
		r.visit(inner, at)
	}
}

// part gives the inner part with this role. The grammar accepts some code without it: then it is a syntax fault, and the part is empty.
func (r *javaScriptReader) part(n *node, field string) *node {
	if inner := n.child(field); inner != nil {
		return inner
	}
	r.refuse(n.line, SyntaxFault)
	return &node{start: n.start, end: n.start, line: n.line, content: n.content, parent: n}
}

// inParentheses gives the expression inside the parentheses, or the part itself.
func inParentheses(n *node) *node {
	if inner := n.named(); n.kind == "parenthesized_expression" && len(inner) > 0 {
		return inner[0]
	}
	return n
}

// program reads the complete file. The code outside each function is the module <main>.
func (r *javaScriptReader) program(root *node, main *module) {
	if first := root.first("hash_bang_line"); first != nil {
		root.children = slices.DeleteFunc(slices.Clone(root.children), func(n *node) bool { return n == first })
	}
	at := javaScriptPlace{place: within(main)}
	for _, statement := range root.children[len(directivesOf(root)):] {
		if !isDeclaration(statement) {
			main.use()
		}
		r.visit(statement, at)
	}
	if main.exists() && len(root.children) > 0 {
		// A script can run twice in one page, so its variables need "var".
		r.enterFrame(main, root, r.startOfProgram(), "var", nil)
		r.insert(endOf(root.children[len(root.children)-1]), "; "+main.call("done", "")+";")
	}
}

// isDeclaration says that a statement of <main> only declares a name, imports, or exports.
func isDeclaration(n *node) bool {
	return n.first("internal_module") != nil || slices.Contains([]string{
		"function_declaration", "generator_function_declaration", "class_declaration", "abstract_class_declaration",
		"lexical_declaration", "variable_declaration", "import_statement", "export_statement", "empty_statement",
		"interface_declaration", "type_alias_declaration", "ambient_declaration", "function_signature", "enum_declaration",
		"import_alias", "module",
	}, n.kind)
}

// directivesOf gives the texts at the start of a file or a function, e.g. "use strict".
func directivesOf(body *node) []*node {
	var all []*node
	for _, statement := range body.children {
		if statement.kind == "{" {
			continue
		}
		if inner := statement.named(); statement.kind != "expression_statement" || len(inner) != 1 || inner[0].kind != "string" {
			break
		}
		all = append(all, statement)
	}
	return all
}

// function reads one function. The frame starts with the body.
func (r *javaScriptReader) function(n *node, at javaScriptPlace) {
	m := r.moduleOf(n, at)
	defaults := []Column{}
	parameters := javaScriptPlace{place: within(m), isEarly: true, defaults: &defaults}
	if n.first("*") != nil {
		// The body starts with the first value, so another call can start between the parameters and the body.
		parameters.noDecision = "default value of a parameter in a generator"
	}
	for _, inner := range n.children {
		switch inner.field {
		case "parameters", "parameter":
			r.visit(inner, parameters)
		case "name", "decorator":
			r.visit(inner, javaScriptPlace{place: at.place, isEarly: at.isEarly, handler: at.handler})
		default:
			// The body comes last. A type has no decision.
		}
	}
	r.body(r.part(n, "body"), m, defaults)
}

func (r *javaScriptReader) moduleOf(n *node, at javaScriptPlace) *module {
	name := n.child("name")
	switch {
	case name == nil:
		return r.unnamed(at.module.name, n.line)
	case n.kind == "method_definition":
		return r.module(nameOfClass(n, "", ".")+cmp.Or(nameOfMember(name), nameOfEmpty), n.line)
	}
	return r.module(name.text(), n.line)
}

// nameOfClass gives the name of the class around a method or a field, with the text after it. Without a name, it gives the other text.
func nameOfClass(member *node, otherwise, after string) string {
	class := member.parent.parent
	if class == nil || member.parent.kind != "class_body" || class.child("name") == nil {
		return otherwise
	}
	return class.child("name").text() + after
}

// nameOfMember gives the name of a method without the quotation marks.
func nameOfMember(name *node) string {
	if name.kind == "string" {
		return strings.Trim(name.text(), `"'`)
	}
	return name.text()
}

// classField reads a field of a class. Its value belongs to no module, so it can have no decision.
func (r *javaScriptReader) classField(n *node, at javaScriptPlace) {
	value := n.child("value")
	for _, inner := range n.children {
		if inner != value {
			r.visit(inner, at)
			continue
		}
		outside := within(r.outside(nameOfClass(n, at.module.name, "")))
		outside.noDecision = "decision in the initial value of a field"
		r.visit(value, javaScriptPlace{place: outside})
	}
}

// conditional reads "if", a loop with a written condition, and "?:".
func (r *javaScriptReader) conditional(n *node, at javaScriptPlace) {
	if n.kind != "for_statement" {
		r.decideAt(r.part(n, "condition"), at)
	} else if condition := n.child("condition"); condition != nil && condition.isNamed && condition.kind != "empty_statement" {
		r.decideAt(condition, at)
	}
	r.visitInner(n, at)
}

func (r *javaScriptReader) decideAt(condition *node, at javaScriptPlace) {
	r.decided(inParentheses(condition), at, r.condition(at.place, condition.line))
}

// operator reads an operator with two values. "&&", "||", and "??" can leave out the right one.
func (r *javaScriptReader) operator(n *node, at javaScriptPlace) {
	left, right := r.part(n, "left"), r.part(n, "right")
	switch r.part(n, "operator").kind {
	case "&&", "||":
		r.decided(left, at, r.condition(at.place, left.line))
	case "??":
		column := r.decision(at.place, n.line, outcomeReached, outcomeUsed)
		r.countBefore(left, at.hit(column))
		r.countUse(right, nil, at, column+1)
	default:
		// The other operators always evaluate both values.
	}
	r.visitInner(n, at)
}

// assignmentWithDecision reads "??=", "||=", and "&&=". The other operators, e.g. "+=", have no decision.
func (r *javaScriptReader) assignmentWithDecision(n *node, at javaScriptPlace) {
	if slices.Contains([]string{"??=", "||=", "&&="}, r.part(n, "operator").kind) {
		column := r.decision(at.place, n.line, outcomeReached, outcomeUsed)
		r.countBefore(n, at.hit(column))
		r.countUse(r.part(n, "right"), n.child("left"), at, column+1)
	}
	r.visitInner(n, at)
}

func (r *javaScriptReader) assignment(n *node, at javaScriptPlace) {
	if n.first("using") != nil {
		r.refuseUnknown(n.line, "using")
	}
	r.destructure(r.part(n, "left"), n.child("right"), at)
}

func (r *javaScriptReader) declarator(n *node, at javaScriptPlace) {
	r.destructure(r.part(n, "name"), n.child("value"), at)
}

// destructure reads a target and its value. The target can be a pattern with default values. The code reaches each of them.
func (r *javaScriptReader) destructure(target, value *node, at javaScriptPlace) {
	defaults := []Column{}
	pattern := at
	pattern.defaults = &defaults
	r.visit(target, pattern)
	if value == nil {
		return
	}
	at.defaults = nil
	if len(defaults) > 0 {
		r.countBefore(value, at.hitEach(defaults))
	}
	r.visit(value, at)
}

// defaultValue reads a default value of a parameter or inside a pattern. A parameter of TypeScript can also have none.
func (r *javaScriptReader) defaultValue(n *node, at javaScriptPlace) {
	value := cmp.Or(n.child("right"), n.child("value"))
	if value == nil {
		r.visitInner(n, at)
		return
	}
	if at.defaults == nil {
		// The grammar accepts "f({ a = 1 })", but this is no pattern.
		r.refuse(n.line, SyntaxFault)
		return
	}
	column := r.decision(at.place, n.line, outcomeReached, outcomeUsed)
	*at.defaults = append(*at.defaults, column)
	r.countUse(value, cmp.Or(n.child("left"), n.child("pattern")), at, column+1)
	for _, inner := range n.children {
		if inner != value {
			r.visit(inner, at)
		}
	}
	at.defaults = nil
	r.visit(value, at)
}

// loopOverList reads "for ... of", "for await ... of", and "for ... in".
func (r *javaScriptReader) loopOverList(n *node, at javaScriptPlace) {
	column := r.decision(at.place, n.line, outcomeEntered, outcomeNext)
	defaults := []Column{}
	pattern := at
	pattern.defaults = &defaults
	r.visit(r.part(n, "left"), pattern)
	if first := n.child("value"); first != nil {
		r.visit(first, at)
	}
	list, body := r.part(n, "right"), r.part(n, "body")
	r.countBefore(list, at.hit(column))
	r.visit(list, at)
	hits := at.hitEach(append([]Column{column + 1}, defaults...)) + ";"
	if body.kind == "statement_block" {
		r.insert(body.start+1, " "+hits)
	} else {
		r.wrap(body.start, endOf(body), "{ "+hits+" ", " }")
	}
	r.visit(body, at)
}

// multiway reads "switch". Several values for one branch are one outcome. Without "default", the implicit one counts too.
func (r *javaScriptReader) multiway(n *node, at javaScriptPlace) {
	body := r.part(n, "body")
	branches, names := branchesOf(body)
	hasDefault := body.first("switch_default") != nil
	if !hasDefault {
		names = append(names, outcomeDefault)
	}
	column := r.decision(at.place, n.line, names...)
	chosen := r.variable(at.module)
	value := inParentheses(r.part(n, "value"))
	r.wrap(value.start, value.end, chosen+" = true, (", ")")
	r.visit(value, at)
	for index, branch := range branches {
		r.insert(r.colonOf(branch), " "+hitOnce(at.module, chosen, column+Column(index)))
	}
	r.visitInner(body, at)
	if !hasDefault {
		text := "default: " + hitOnce(at.module, chosen, column+Column(len(branches)))
		if len(branches) > 0 {
			text = "; " + text
		}
		r.insert(body.end-1, text)
	}
}

// branchesOf gives the last clause of each branch, and the names of the outcomes. A clause without a statement belongs to the next one.
func branchesOf(body *node) (branches []*node, names []string) {
	clauses := body.named()
	name := ""
	for index, clause := range clauses {
		if clause.kind == "switch_default" {
			name = outcomeDefault
		}
		if clause.child("body") == nil && index < len(clauses)-1 {
			continue
		}
		branches = append(branches, clause)
		names = append(names, cmp.Or(name, outcomeOfBranch(len(branches)-1)))
		name = ""
	}
	return branches, names
}

// colonOf gives the offset after the ":" of a clause.
func (r *javaScriptReader) colonOf(clause *node) int {
	if colon := clause.first(":"); colon != nil {
		return colon.end
	}
	r.refuse(clause.line, SyntaxFault)
	return clause.end
}

// try reads "try". Its handler is a decision: entered or not.
func (r *javaScriptReader) try(n *node, at javaScriptPlace) {
	body, handler := r.part(n, "body"), n.child("handler")
	inside := at
	inside.place = at.inTry(handler != nil)
	if handler == nil {
		r.visit(body, inside)
	} else {
		column := r.decision(at.place, handler.line, outcomeReached, outcomeUsed)
		mark := r.variable(at.module)
		r.insert(body.start+1, " "+at.hit(column)+"; "+mark+" = "+at.module.call("mark", "")+";")
		r.visit(body, inside)
		r.handler(handler, at, mark, column+1)
	}
	if last := n.child("finalizer"); last != nil {
		at.place = at.inFinally()
		r.visit(last, at)
	}
}

// handler reads "catch". It takes back the counts of the interrupted "try" block.
func (r *javaScriptReader) handler(n *node, at javaScriptPlace, mark string, column Column) {
	defaults := []Column{}
	if parameter := n.child("parameter"); parameter != nil {
		pattern := at
		pattern.handler, pattern.defaults = mark, &defaults
		r.visit(parameter, pattern)
	}
	body := r.part(n, "body")
	r.insert(body.start+1, " "+at.module.call("reset", mark)+"; "+at.hitEach(append([]Column{column}, defaults...))+";")
	r.visit(body, at)
}

func (r *javaScriptReader) returned(n *node, at javaScriptPlace) {
	r.jump(at.place, n.line, "return")
	if values := n.named(); len(values) > 0 {
		r.exit(values[0], at.module)
	} else {
		r.insert(n.start+len("return"), " "+at.module.call("done", ""))
	}
	r.visitInner(n, at)
}

// thrown reads "throw". It is an exit only outside each "try" block with a handler.
func (r *javaScriptReader) thrown(n *node, at javaScriptPlace) {
	r.jump(at.place, n.line, "throw")
	if values := n.named(); len(values) > 0 && !at.isCaught {
		r.exit(values[0], at.module)
	}
	r.visitInner(n, at)
}
