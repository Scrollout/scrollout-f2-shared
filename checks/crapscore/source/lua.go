package source

import (
	"fmt"
	"strings"

	lua "github.com/tree-sitter-grammars/tree-sitter-lua/bindings/go"
)

// luaReader reads one file of Lua. A statement can always share its line with the inserted text.
type luaReader struct {
	file *file
	// visitors has a function for each part with a rule. The function reads the inner parts too.
	visitors map[string]func(n *node, in *module)
}

func readLua(input Input) Output {
	parsed := newFile(input, LanguageLua)
	root := parsed.parse(lua.Language())
	if root == nil {
		return parsed.output()
	}
	return withMain(input, LanguageLua, func(f *file, main *module) { newLuaReader(f).chunk(root, main) })
}

func newLuaReader(f *file) *luaReader {
	r := &luaReader{file: f}
	r.visitors = map[string]func(*node, *module){
		"attribute":            r.attribute,
		"binary_expression":    r.operator,
		"elseif_statement":     r.conditional,
		"for_statement":        r.loop,
		"function_call":        r.call,
		"function_declaration": r.function,
		"function_definition":  r.function,
		"goto_statement":       r.jump,
		"if_statement":         r.conditional,
		"repeat_statement":     r.conditional,
		"return_statement":     r.leave,
		"while_statement":      r.conditional,
		"assignment_statement": r.inner,
		"break_statement":      r.inner,
		"do_statement":         r.inner,
		"else_statement":       r.inner,
		"empty_statement":      r.inner,
		"label_statement":      r.inner,
	}
	return r
}

// visit reads one part. A statement without a visitor has no rule.
func (r *luaReader) visit(n *node, in *module) {
	visitor := r.visitors[n.kind]
	switch {
	case visitor != nil:
		visitor(n, in)
	case strings.HasSuffix(n.kind, "_statement"):
		r.file.refuseUnknown(n.line, strings.TrimSuffix(n.kind, "_statement"))
	default:
		r.inner(n, in)
	}
}

func (r *luaReader) inner(n *node, in *module) {
	for _, part := range n.children {
		r.visit(part, in)
	}
}

// chunk reads the code outside each function.
func (r *luaReader) chunk(root *node, main *module) {
	all := luaStatements(root)
	for _, statement := range all {
		if statement.kind != "function_declaration" && statement.kind != "label_statement" {
			main.use()
		}
		r.visit(statement, main)
	}
	if len(r.file.modules) == 0 || len(all) == 0 {
		return
	}
	text := fmt.Sprintf("local %s = require(%q); ", recorder, r.file.input.Recorder)
	if main.exists() {
		text += "local " + main.frame() + " = " + main.enter() + "; "
		if last := all[len(all)-1]; last.kind != "return_statement" {
			r.file.insert(last.end, " "+main.call("done", ""))
		}
	}
	r.file.start(all[0].start, text)
}

// luaStatements gives the statements of a block, without the first line for the shell and without a ";" alone.
func luaStatements(block *node) []*node {
	var all []*node
	for _, statement := range block.named() {
		if statement.kind != "hash_bang_line" && statement.kind != "empty_statement" {
			all = append(all, statement)
		}
	}
	return all
}

func (r *luaReader) function(n *node, outer *module) {
	parameters, end := n.child("parameters"), n.first("end")
	if parameters == nil || end == nil {
		r.file.refuse(n.line, SyntaxFault)
		return
	}
	in := r.module(n, outer)
	hasEnd := true
	if body := n.child("body"); body != nil {
		r.inner(body, in)
		all := luaStatements(body)
		hasEnd = len(all) == 0 || all[len(all)-1].kind != "return_statement"
	}
	r.file.insert(parameters.end, " local "+in.frame()+" = "+in.enter()+";")
	if hasEnd {
		r.file.insert(end.start, " "+in.call("done", "")+" ")
	}
}

// module adds the module of a function. The name of a method has a point.
func (r *luaReader) module(n *node, outer *module) *module {
	name := n.child("name")
	if name == nil {
		return r.file.unnamed(outer.name, n.line)
	}
	return r.file.module(strings.ReplaceAll(strings.Join(strings.Fields(name.text()), ""), ":", "."), n.line)
}

// conditional reads "if", "elseif", "while", and "repeat".
func (r *luaReader) conditional(n *node, in *module) {
	condition := n.child("condition")
	if condition == nil {
		r.file.refuse(n.line, SyntaxFault)
		return
	}
	separate(r.file, condition.start)
	r.file.decide(in, in.condition(), condition.start, condition.end)
	r.inner(n, in)
}

// loop reads "for" with a range of numbers or with a list.
func (r *luaReader) loop(n *node, in *module) {
	begin := n.first("do")
	if begin == nil {
		r.file.refuse(n.line, SyntaxFault)
		return
	}
	entered := in.decision(outcomeEntered, outcomeNext)
	r.file.insert(n.start, in.hit(entered)+"; ")
	r.file.insert(begin.end, " "+in.hit(entered+1)+";")
	r.inner(n, in)
}

// operator counts the left part of "and" and "or".
func (r *luaReader) operator(n *node, in *module) {
	left := n.child("left")
	if left != nil && (n.first("and") != nil || n.first("or") != nil) {
		separate(r.file, left.start)
		r.file.decide(in, in.condition(), left.start, left.end)
	}
	r.inner(n, in)
}

// leave reads "return". It must stay the last statement of its block.
func (r *luaReader) leave(n *node, in *module) {
	if values := n.first("expression_list"); values != nil {
		separate(r.file, values.start)
		r.file.done(in, values.start, values.end)
	} else {
		r.file.insert(n.start, in.call("done", "")+"; ")
	}
	r.inner(n, in)
}

// call reads a call. A direct call of "error" is an exit.
func (r *luaReader) call(n *node, in *module) {
	name, arguments := n.child("name"), n.child("arguments")
	if name != nil && name.kind == "identifier" && name.text() == "error" && arguments != nil {
		r.fault(arguments, in)
	}
	r.inner(n, in)
}

func (r *luaReader) fault(arguments *node, in *module) {
	begin, values := arguments.first("("), arguments.named()
	if len(values) == 0 {
		// "error()" has no value. A text or a table can stand without parentheses, but then it is a value.
		if begin != nil {
			r.file.insert(begin.end, in.call("done", ""))
		}
		return
	}
	if begin == nil {
		r.file.wrap(arguments.start, arguments.end, "(", ")")
	}
	r.file.done(in, values[0].start, values[len(values)-1].end)
}

func (r *luaReader) jump(n *node, _ *module) { r.file.refuseUnknown(n.line, "goto") }

// attribute refuses "<close>", because it calls a function at the end of the block.
func (r *luaReader) attribute(n *node, _ *module) {
	if name := n.first("identifier"); name != nil && name.text() == "close" {
		r.file.refuseUnknown(n.line, "<close>")
	}
}
