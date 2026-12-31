package source

import (
	"fmt"
	"slices"
	"strings"
)

// variable gives a further variable of a frame. Its declaration stands after the start of the frame.
func (r *javaScriptReader) variable(m *module) string {
	name := m.mark()
	r.variables[m] = append(r.variables[m], name)
	return name
}

// enterFrame inserts the start of a frame. A text such as "use strict" stays in front of it. The code reaches each default value
// of a parameter, so the start counts it.
func (r *javaScriptReader) enterFrame(m *module, body *node, offset int, keyword string, defaults []Column) {
	text := " " + keyword + " " + strings.Join(append([]string{m.frame() + " = " + m.enter()}, r.variables[m]...), ", ") + "; "
	if len(defaults) > 0 {
		text += javaScriptPlace{place: within(m)}.hitEach(defaults) + "; "
	}
	if directives := directivesOf(body); len(directives) > 0 {
		// The text can end without a semicolon.
		offset, text = directives[len(directives)-1].end, ";"+text
	}
	r.start(offset, text)
}

// startOfProgram gives the start of the first line that is not for the operating system.
func (r *javaScriptReader) startOfProgram() int {
	text := string(r.input.Content)
	if !strings.HasPrefix(text, "#!") {
		return 0
	}
	line, _, _ := strings.Cut(text, "\n")
	return min(len(line)+1, len(text))
}

// endOf gives the end of the last character of a statement. Without a semicolon, the grammar counts a comment after it as a part of it.
func endOf(statement *node) int {
	for len(statement.children) > 0 {
		statement = statement.children[len(statement.children)-1]
	}
	return statement.end
}

// body reads the body of a function. An arrow function with only an expression gets a block with "return".
func (r *javaScriptReader) body(body *node, m *module, defaults []Column) {
	at := javaScriptPlace{place: within(m)}
	if body.kind == "statement_block" {
		r.visitInner(body, at)
		r.enterFrame(m, body, body.start+1, "let", defaults)
		r.insert(body.end-1, "; "+m.call("done", "")+"; ")
		return
	}
	r.wrap(body.start, body.end, "return ", "; }")
	r.done(m, body.start, body.end)
	r.visit(body, at)
	r.enterFrame(m, body, body.start, "{ let", defaults)
}

// hit gives the expression that counts one outcome.
func (at javaScriptPlace) hit(column Column) string {
	switch {
	case at.isEarly:
		return fmt.Sprintf("%s.early(%d, %d)", recorder, at.module.number(), column)
	case at.handler != "":
		// The start of the handler takes back all counts since the mark. So the mark must have this count too.
		return fmt.Sprintf("%s, %s, %s = %s", at.module.call("reset", at.handler), at.module.hit(column), at.handler, at.module.call("mark", ""))
	}
	return at.module.hit(column)
}

func (at javaScriptPlace) hitEach(columns []Column) string {
	hits := make([]string, 0, len(columns))
	for _, column := range columns {
		hits = append(hits, at.hit(column))
	}
	return strings.Join(hits, ", ")
}

// hitOnce gives the statement that counts the branch that "switch" takes. A branch before it can continue there: this is no further outcome.
func hitOnce(m *module, chosen string, column Column) string {
	return fmt.Sprintf("if (%s) { %s; %s = false; }", chosen, m.hit(column), chosen)
}

// decided counts both outcomes of a condition, and keeps its value.
func (r *javaScriptReader) decided(condition *node, at javaScriptPlace, column Column) {
	if !at.isEarly && at.handler == "" {
		r.keepApart(condition)
		r.decide(at.module, column, condition.start, condition.end)
		return
	}
	before := fmt.Sprintf("((crapValue) => (crapValue ? (%s) : (%s), crapValue))((", at.hit(column), at.hit(column+1))
	r.wrap(condition.start, condition.end, before, "))")
}

// exit completes the path with the value of "return" or "throw".
func (r *javaScriptReader) exit(value *node, m *module) {
	r.keepApart(value)
	r.done(m, value.start, value.end)
}

// keepApart adds a space if a word stands directly before the value, e.g. in return"a". The inserted text starts with a word too.
func (r *javaScriptReader) keepApart(value *node) {
	if before := value.content[:value.start]; len(before) > 0 && !strings.ContainsRune(" \t\n(", rune(before[len(before)-1])) {
		r.wrap(value.start, value.end, " ", "")
	}
}

// countBefore counts something directly before the evaluation of an expression.
func (r *javaScriptReader) countBefore(n *node, hits string) {
	r.wrap(n.start, n.end, "("+hits+", (", "))")
}

// countUse counts the evaluation of a value. Its target is the variable that gets it, or nil.
func (r *javaScriptReader) countUse(value, target *node, at javaScriptPlace, column Column) {
	before, after := "("+at.hit(column)+", (", "))"
	if at.isEarly {
		// The value can call the same function. So the count comes after it.
		before = fmt.Sprintf("%s.early(%d, %d, (", recorder, at.module.number(), column)
	}
	if isVariable(target) && isWithoutName(value) {
		// Without the call around it, the function gets the name of the variable. The property gives it the same name.
		before, after = before+`{ ["`+target.text()+`"]: `, ` }["`+target.text()+`"]`+after
	}
	r.wrap(value.start, value.end, before, after)
}

func isVariable(target *node) bool {
	return target != nil && (target.kind == "identifier" || target.kind == "shorthand_property_identifier_pattern")
}

// isWithoutName says that the value is a function or a class without a name of its own.
func isWithoutName(value *node) bool {
	kinds := []string{"arrow_function", "function_expression", "generator_function", "class"}
	around := []string{"parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression"}
	for inner := value.named(); slices.Contains(around, value.kind) && len(inner) > 0; inner = value.named() {
		value = inner[0]
	}
	return slices.Contains(kinds, value.kind) && value.child("name") == nil
}

// expressionStatement can start with inserted parentheses, or stand after an inserted one. Without a semicolon in front of it,
// it could then continue the statement before it.
func (r *javaScriptReader) expressionStatement(n *node, at javaScriptPlace) {
	known := len(r.inserted)
	r.visitInner(n, at)
	isInList := slices.Contains([]string{"program", "statement_block", "switch_case", "switch_default"}, n.parent.kind)
	isWrapped := slices.ContainsFunc(r.inserted[known:], func(i insertion) bool { return i.offset == n.start && i.group == groupBefore })
	if isInList && (isWrapped || strings.ContainsAny(n.text()[:1], "([`+-/<")) {
		// Node.js removes one semicolon together with a type in front of it.
		r.start(n.start, ";;")
	}
}

// chain reads one part of a chain such as "a?.b.c?.(d)". Each "?." is a decision: it ends the complete chain, or not.
func (r *javaScriptReader) chain(n *node, at javaScriptPlace) {
	if isOptional(n) {
		column := r.decision(at.place, n.line, outcomeReached, outcomeUsed)
		reached := at.hit(column)
		if before := optionalBefore(n); before != nil {
			// The code reaches this "?." only if the one before it does not end the chain.
			r.next[before] = ", " + reached
			reached = ""
		}
		used := at.hit(column+1) + r.next[n]
		if n.kind == "call_expression" {
			r.optionalCall(n, reached, used)
		} else {
			r.optionalMember(n, reached, used)
		}
	}
	r.visitInner(n, at)
}

// optionalMember looks at the object. The object does not change, so the "?." after it still ends the chain.
func (r *javaScriptReader) optionalMember(n *node, reached, used string) {
	object := r.part(n, "object")
	if reached != "" {
		reached += ", "
	}
	r.wrap(object.start, object.end, "((crapValue) => ("+reached+"crapValue == null || ("+used+"), crapValue))((", "))")
}

// optionalCall counts the use inside the arguments, because the code evaluates them only if the function exists.
// An empty list adds no argument. A call around the function would change its "this".
func (r *javaScriptReader) optionalCall(n *node, reached, used string) {
	target, arguments := r.part(n, "function"), r.part(n, "arguments")
	if !isSimpleTarget(target) {
		r.refuse(n.line, "optional call with a complex target")
		return
	}
	if reached != "" {
		first := target
		for inner := objectOf(first); inner != nil; inner = objectOf(first) {
			first = inner
		}
		r.countBefore(first, reached)
	}
	text := "...(" + used + ", [])"
	if len(arguments.named()) > 0 {
		text += ", "
	}
	r.insert(arguments.start+1, text)
}

// isSimpleTarget says that the function of an optional call has only names, "this", literals, ".", "?.", and "[ ]".
func isSimpleTarget(target *node) bool {
	switch target.kind {
	case "identifier", "property_identifier", "private_property_identifier", "this", "string", "number", "true", "false", "null",
		"undefined", "optional_chain", "string_fragment", "escape_sequence":
		return true
	case "member_expression", "subscript_expression", "non_null_expression", "template_string":
		return !slices.ContainsFunc(target.named(), func(inner *node) bool { return !isSimpleTarget(inner) })
	}
	return false
}

// objectOf gives the part of a chain before the last ".", "[ ]", or call. It is nil at the start of the chain.
func objectOf(n *node) *node {
	switch n.kind {
	case "member_expression", "subscript_expression":
		return n.child("object")
	case "call_expression":
		return n.child("function")
	case "non_null_expression":
		return n.children[0]
	}
	return nil
}

// optionalBefore gives the part with the "?." before this one in the same chain, or nil.
func optionalBefore(n *node) *node {
	for before := objectOf(n); before != nil; before = objectOf(before) {
		if isOptional(before) {
			return before
		}
	}
	return nil
}

func isOptional(n *node) bool {
	return n.kind != "non_null_expression" && (n.first("optional_chain") != nil || n.first("?.") != nil)
}
