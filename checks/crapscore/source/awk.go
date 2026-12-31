package source

import (
	"errors"
	"reflect"
	"strings"

	"github.com/benhoyt/goawk/lexer"
	"github.com/benhoyt/goawk/parser"
)

// readAwkText adds an awk program inside a file: all its rules together are one module, and each function is another one.
func readAwkText(into *file, text *shellText) {
	rules := into.script(LanguageAwk, text.line(1))
	program, err := parser.ParseProgram(text.content, nil)
	if err != nil {
		line := 1
		if fault, isFound := errors.AsType[*parser.ParseError](err); isFound {
			line = fault.Position.Line
		}
		into.refuse(text.line(line), SyntaxFault)
		return
	}
	r := awkReader{into, text.line(1)}
	tree := program.Program
	for _, action := range tree.Actions {
		// A pattern is a condition. Two patterns are the start and the end of a range.
		for _, pattern := range action.Pattern {
			_ = rules.condition()
			r.walk(rules, pattern)
		}
		r.walk(rules, action.Stmts)
	}
	r.walk(rules, tree.Begin)
	r.walk(rules, tree.End)
	for _, function := range tree.Functions {
		inner := into.module(function.Name, text.line(function.Pos.Line))
		inner.language = LanguageAwk
		r.walk(inner, function.Body)
	}
}

type awkReader struct {
	file *file
	line int
}

func (r awkReader) walk(m *module, tree any) {
	walkTree(reflect.ValueOf(tree), func(part reflect.Value) bool {
		r.decision(m, part)
		return true
	})
}

// decision adds the decision of one part. The types of the tree are in an internal package, so only their names are known here.
func (r awkReader) decision(m *module, part reflect.Value) {
	r.command(part)
	switch name := part.Type().Name(); name {
	case "IfStmt", "WhileStmt", "DoWhileStmt", "CondExpr":
		_ = m.condition()
	case "ForStmt":
		if !part.FieldByName("Cond").IsNil() {
			_ = m.condition()
		}
	case "ForInStmt":
		_ = m.decision(outcomeEntered, outcomeNext)
	case "BinaryExpr":
		if sign := part.FieldByName("Op").Interface(); sign == lexer.AND || sign == lexer.OR {
			_ = m.condition()
		}
	case "BlockStmt", "ExprStmt", "PrintStmt", "PrintfStmt", "DeleteStmt", "GetlineExpr",
		// These statements only end a loop, a rule, or a function.
		"BreakStmt", "ContinueStmt", "NextStmt", "NextfileStmt", "ExitStmt", "ReturnStmt",
		// The parts of an expression.
		"FieldExpr", "NamedFieldExpr", "UnaryExpr", "InExpr", "NumExpr", "StrExpr", "RegExpr", "VarExpr", "IndexExpr", "AssignExpr",
		"AugAssignExpr", "IncrExpr", "CallExpr", "UserCallExpr", "MultiExpr", "GroupingExpr", "Position":
	default:
		r.file.refuseUnknown(r.line, name)
	}
}

// command refuses a text with a decision that awk gives to a shell: with "system", or in a pipe.
func (r awkReader) command(part reflect.Value) {
	var command reflect.Value
	switch part.Type().Name() {
	case "CallExpr":
		if part.FieldByName("Func").Interface() == lexer.F_SYSTEM {
			command = part.FieldByName("Args")
		}
	case "GetlineExpr":
		command = part.FieldByName("Command")
	case "PrintStmt", "PrintfStmt":
		command = part.FieldByName("Dest")
	default:
	}
	texts := &strings.Builder{}
	if command.IsValid() {
		walkTree(command, func(inner reflect.Value) bool {
			if inner.Type().Name() == "StrExpr" {
				_, _ = texts.WriteString(inner.FieldByName("Value").String() + " ")
			}
			return true
		})
	}
	if shellHasDecision(texts.String()) {
		r.file.refuseUnknown(r.line, "text for a shell inside awk")
	}
}

// walkTree visits each struct of a syntax tree, the outer one first. It uses only the exported fields.
// The visit says if the walk goes on to the inner parts.
func walkTree(value reflect.Value, visit func(reflect.Value) bool) {
	switch value.Kind() { //nolint:exhaustive // Each other kind has no inner parts.
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			walkTree(value.Elem(), visit)
		}
	case reflect.Slice:
		for index := range value.Len() {
			walkTree(value.Index(index), visit)
		}
	case reflect.Struct:
		if !visit(value) {
			return
		}
		for index := range value.NumField() {
			if value.Type().Field(index).IsExported() {
				walkTree(value.Field(index), visit)
			}
		}
	default:
	}
}
