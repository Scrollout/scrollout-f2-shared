package source

import (
	"fmt"
	"slices"
	"strings"
)

// isPythonCompound says that a statement has blocks. No other statement can stand in front of it on its line.
func isPythonCompound(statement *node) bool {
	return slices.Contains([]string{
		"class_definition", "decorated_definition", "for_statement", "function_definition", "if_statement",
		"match_statement", "try_statement", "while_statement", "with_statement",
	}, statement.kind)
}

// pythonIndentation gives the text between the start of the line and the statement.
func pythonIndentation(statement *node) string {
	before := string(statement.content[:statement.start])
	line := before[strings.LastIndexAny(before, "\r\n")+1:]
	return strings.TrimPrefix(line, "\ufeff")
}

func startsPythonLine(statement *node) bool {
	return strings.Trim(pythonIndentation(statement), " \t\f") == ""
}

// beforePython gives a statement for the place in front of another one. If this one has blocks, the new one gets its own line.
func beforePython(statement *node, text string) string {
	if isPythonCompound(statement) {
		return text + "\n" + pythonIndentation(statement)
	}
	return text + "; "
}

// frame starts the frame of a function, and completes its path at the end of the body. A text at the start stays the first statement.
func (r *pythonReader) frame(body []*node, in *module) {
	start := in.frame() + " = " + in.enter()
	last := body[len(body)-1]
	switch {
	case !isPythonText(body[0]):
		r.file.start(body[0].start, beforePython(body[0], start))
	case len(body) > 1:
		r.file.start(body[1].start, beforePython(body[1], start))
	default:
		r.file.start(body[0].end, "; "+start)
	}
	r.finish(last, in)
}

// finish completes the path after the last statement of a body, if the call can reach this place.
func (r *pythonReader) finish(last *node, in *module) {
	if last.kind == "return_statement" || last.kind == "raise_statement" {
		return
	}
	// A block can end with a comment, so the end of its last part counts.
	end := last
	for len(end.children) > 0 {
		end = end.children[len(end.children)-1]
	}
	separator := "; "
	if isPythonCompound(last) {
		separator = "\n" + pythonIndentation(last)
	}
	r.file.insert(end.end, separator+in.call("done", ""))
}

// separate adds a space between a keyword and the inserted text. The original can be "if(a)" or "return(a)".
func separate(f *file, offset int) {
	if offset > 0 && (f.input.Content[offset-1]|0x20) >= 'a' && (f.input.Content[offset-1]|0x20) <= 'z' {
		f.insert(offset, " ")
	}
}

// countAfter counts one outcome after the evaluation of a value.
func (r *pythonReader) countAfter(in *module, column Column, start, end int) {
	r.file.wrap(start, end, "((", "), "+in.hit(column)+")[0]")
}

// comparison reads "a < b < c". The second comparison runs only if the first one is true, and only then Python evaluates c.
// So the evaluation of b counts as "reached", and the one of c as "used". Each value stays at its place, so it is evaluated once.
func (r *pythonReader) comparison(n *node, at pythonPlace) {
	values := n.named()
	var reached []Column
	for range len(values) - 2 {
		reached = append(reached, r.file.decision(at.place, n.line, outcomeReached, outcomeUsed))
	}
	for index, value := range values {
		if index == 0 || len(reached) == 0 {
			continue
		}
		before, after := "(0, (", "))[1]"
		if index > 1 {
			before = "(" + at.module.hit(reached[index-2]+1) + ", ("
		}
		if index <= len(reached) {
			after = "), " + at.module.hit(reached[index-1]) + ")[1]"
		}
		r.file.wrap(value.start, value.end, before, after)
	}
	r.inner(n, at)
}

func (r *pythonReader) comprehension(n *node, at pythonPlace) {
	for _, part := range n.children {
		r.clause(part, at)
	}
}

// clause reads one part of a comprehension. Only an expression fits in, so a further "if" counts each iteration.
func (r *pythonReader) clause(n *node, at pythonPlace) {
	switch n.kind {
	case "for_in_clause":
		list := r.need(n, n.child("right"))
		entered := r.file.decision(at.place, n.line, outcomeEntered, outcomeNext)
		r.countAfter(at.module, entered, list.start, list.end)
		r.iteration(n, at.module, entered+1)
		r.target(n, at)
		at.isIterable = true
		r.visit(list, at)
	case "if_clause":
		r.condition(r.needAt(n, 0), at)
		r.inner(n, at)
	default:
		r.visit(n, at)
	}
}

func (r *pythonReader) iteration(clause *node, in *module, next Column) {
	r.file.insert(clause.end, " if ("+in.hit(next)+", 1)[1]")
}

func (r *pythonReader) target(clause *node, at pythonPlace) {
	r.visit(r.need(clause, clause.child("left")), at)
}

// generator reads a generator expression. Its frame needs a variable of its own, so its first loop takes pairs of the frame and
// the next value. An inserted generator makes them. After the last value it completes the path, and then its list is empty.
// The code of the first list stays outside, because Python evaluates it at once.
func (r *pythonReader) generator(n *node, at pythonPlace) {
	in := r.file.unnamed(at.module.name, n.line)
	inside := pythonPlace{place: within(in), isIterable: at.isIterable}
	first := r.need(n, n.first("for_in_clause"))
	list := r.need(first, first.child("right"))
	entered := in.decision(outcomeEntered, outcomeNext)
	for _, part := range n.children {
		if part != first {
			r.clause(part, inside)
			continue
		}
		target := r.need(first, first.child("left"))
		separate(r.file, target.start)
		r.file.wrap(target.start, target.end, in.frame()+", (", ")")
		r.target(first, inside)
		r.file.wrap(list.start, list.end, "", ")))")
		r.iteration(first, in, entered+1)
		at.isIterable = true
		r.visit(list, at)
	}
	loop := "for"
	if first.first("async") != nil {
		loop = "async for"
	}
	// The start of the frame needs the number of columns, so this text comes after the walk.
	r.file.start(list.start, fmt.Sprintf(
		"(lambda %[1]s, crapItems: ((%[1]s, crapItem) for crapStep in (0, 1) %[2]s crapItem in (crapItems, %[3]s if crapStep == 0 else %[4]s)[0]))"+
			"(%[5]s, (crapItem %[2]s crapItem in (",
		in.frame(), loop, in.hit(entered), in.call("done", "0"), in.enter()))
}

// lambda reads a function without a name. Its frame is a variable of the function, or the parameter of an inner one where Python forbids ":=".
func (r *pythonReader) lambda(n *node, at pythonPlace) {
	in := r.file.unnamed(at.module.name, n.line)
	if parameters := n.child("parameters"); parameters != nil {
		r.visit(parameters, at)
	}
	body := r.need(n, n.child("body"))
	start, separator, end := "("+in.frame()+" := ", ", ", ")[1]"
	if at.isIterable {
		start, separator, end = "(lambda "+in.frame()+"=", ": ", ")()"
	}
	r.file.wrap(body.start, body.end, "", "))"+end)
	r.visit(body, pythonPlace{place: within(in), isIterable: at.isIterable})
	r.file.start(body.start, start+in.enter()+separator+strings.TrimSuffix(in.call("done", "("), ")"))
}

// try reads a "try" statement. The counts of the interrupted block do not count for a call whose handler runs.
func (r *pythonReader) try(n *node, at pythonPlace) {
	entered, mark := r.handlers(n, at)
	block, final := at, at
	block.place, final.place = at.inTry(len(entered) > 0), at.inFinally()
	for _, part := range n.children {
		switch part.kind {
		case "block":
			r.visit(part, block)
		case "except_clause":
			r.handler(part, at, at.module.hit(entered[0]), mark)
			entered, mark = entered[1:], ""
		case "finally_clause":
			r.inner(part, final)
		default:
			r.visit(part, at)
		}
	}
}

// handlers adds one decision for each "except" clause. It gives the column of each entered one, and the variable that keeps the
// counts from the start of the block.
func (r *pythonReader) handlers(n *node, at pythonPlace) (entered []Column, mark string) {
	var counts []string
	for _, part := range n.children {
		if part.kind == "except_clause" {
			reached := r.file.decision(at.place, part.line, outcomeReached, outcomeEntered)
			entered = append(entered, reached+1)
			counts = append(counts, at.module.hit(reached))
		}
	}
	if len(entered) == 0 {
		return nil, ""
	}
	mark = at.module.mark()
	if at.class != "" {
		// A class keeps each variable of its body. An enumeration does not take such a name as a member.
		mark = "__" + mark + "__"
	}
	counts = append(counts, mark+" = "+at.module.call("mark", ""))
	r.file.insert(n.start, beforePython(n, strings.Join(counts, "; ")))
	return entered, mark
}

// handler reads one "except" clause. The first one takes the counts back, before Python evaluates its type.
func (r *pythonReader) handler(n *node, at pythonPlace, text, mark string) {
	if star := n.first("*"); star != nil {
		r.file.refuseUnknown(n.line, "except*")
	}
	body := r.need(n, n.first("block"))
	var types []*node
	for _, part := range n.children {
		if part.field == "value" {
			types = append(types, part)
		}
		if part != body {
			r.visit(part, at)
		}
	}
	reset := at.module.call("reset", mark)
	switch {
	case mark == "":
	case len(types) == 0:
		text = reset + "; " + text
	default:
		first, last := types[0], types[len(types)-1]
		if first.kind == "as_pattern" {
			first = r.needAt(first, 0)
			last = first
		}
		r.file.wrap(first.start, last.end, "("+reset+", (", "))[1]")
	}
	r.block(body, at, text)
}

// match reads a "match" statement. Without a default branch, the implicit one follows from the number of evaluations of the subject.
func (r *pythonReader) match(n *node, at pythonPlace) {
	body := r.need(n, n.child("body"))
	var outcomes []string
	hasDefault := false
	for index, branch := range body.named() {
		outcomes = append(outcomes, outcomeOfBranch(index))
		hasDefault = hasDefault || isPythonDefault(branch)
	}
	if len(outcomes) == 0 {
		r.file.refuse(n.line, SyntaxFault)
		return
	}
	if !hasDefault {
		outcomes = append(outcomes, outcomeReached)
	}
	column := r.file.decision(at.place, n.line, outcomes...)
	if subject := n.children[1 : len(n.children)-2]; !hasDefault && len(subject) > 0 {
		// A comma after the last value is a part of the subject.
		r.countAfter(at.module, column+Column(len(outcomes)-1), subject[0].start, subject[len(subject)-1].end)
	}
	for _, part := range n.children {
		if part != body {
			r.visit(part, at)
		}
	}
	for index, branch := range body.named() {
		r.branch(branch, at, at.module.hit(column+Column(index)))
	}
}

func (r *pythonReader) branch(n *node, at pythonPlace, text string) {
	if guard := n.child("guard"); guard != nil {
		r.condition(r.needAt(guard, 0), at)
		r.inner(guard, at)
	}
	r.block(r.need(n, n.child("consequence")), at, text)
}

// isPythonDefault says that a branch takes each value.
func isPythonDefault(branch *node) bool {
	return branch.child("guard") == nil && takesEachValue(branch)
}

// takesEachValue looks at the only pattern of a part: "_" or a name, also in parentheses, before "as", or after the last "|".
func takesEachValue(outer *node) bool {
	if outer.first(",") != nil {
		return false
	}
	pattern := outer.first("case_pattern")
	if pattern == nil || len(pattern.children) == 0 {
		return false
	}
	only := pattern.children[0]
	switch only.kind {
	case "_":
		return true
	case "dotted_name":
		return len(only.children) == 1
	case "union_pattern":
		return only.children[len(only.children)-1].kind == "_"
	case "as_pattern", "tuple_pattern":
		return takesEachValue(only)
	}
	return false
}
