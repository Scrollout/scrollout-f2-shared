package source

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"strconv"
)

// goReader reads one file of Go.
type goReader struct {
	file   *file
	tokens *token.File
}

func readGo(input Input) Output {
	f := newFile(input, LanguageGo)
	files := token.NewFileSet()
	tree, err := parser.ParseFile(files, "", input.Content, 0)
	if err != nil {
		f.refuse(goLineOfFault(err, input.Content), SyntaxFault)
		return f.output()
	}
	g := &goReader{file: f, tokens: files.File(tree.FileStart)}
	for _, declaration := range tree.Decls {
		g.declaration(declaration)
	}
	if len(f.modules) > 0 {
		f.start(g.offset(tree.Name.End()), "; import "+recorder+" "+strconv.Quote(input.Recorder))
	}
	return f.output()
}

// goLineOfFault gives the line of the first fault. It counts the lines itself, because a "//line" comment changes the number in the fault.
func goLineOfFault(err error, content []byte) int {
	var faults scanner.ErrorList
	if !errors.As(err, &faults) || len(faults) == 0 {
		return 1
	}
	return 1 + bytes.Count(content[:min(faults[0].Pos.Offset, len(content))], []byte("\n"))
}

func (g *goReader) offset(position token.Pos) int { return g.tokens.Offset(position) }

// line gives the line in this file. A "//line" comment does not change it.
func (g *goReader) line(position token.Pos) int { return g.tokens.PositionFor(position, false).Line }

func (g *goReader) declaration(declaration ast.Decl) {
	switch declaration := declaration.(type) {
	case *ast.FuncDecl:
		// A function without a body is in another language, so it has no code here.
		if declaration.Body != nil {
			g.function(g.file.module(goNameOf(declaration), g.line(declaration.Pos())), declaration.Type, declaration.Body)
		}
	case *ast.GenDecl:
		for _, specification := range declaration.Specs {
			if variables, isValue := specification.(*ast.ValueSpec); isValue && declaration.Tok == token.VAR {
				g.variables(variables)
			}
		}
	default:
		// The parser gives no other declaration for a correct file.
	}
}

// goNameOf gives "Type.Method" for a method, also for one of a pointer or of a generic type.
func goNameOf(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return function.Name.Name
	}
	receiver := function.Recv.List[0].Type
	for {
		switch outer := receiver.(type) {
		case *ast.ParenExpr:
			receiver = outer.X
		case *ast.StarExpr:
			receiver = outer.X
		case *ast.IndexExpr:
			receiver = outer.X
		case *ast.IndexListExpr:
			receiver = outer.X
		case *ast.Ident:
			return outer.Name + "." + function.Name.Name
		default:
			return function.Name.Name
		}
	}
}

// variables reads the initial values of package variables. A function without a name gets the name of its variable.
// If one value gives several variables, it is the name of the first one.
func (g *goReader) variables(variables *ast.ValueSpec) {
	for index, value := range variables.Values {
		name := variables.Names[min(index, len(variables.Names)-1)].Name
		at := within(g.file.outside(name))
		at.noDecision = "decision in the initial value of a package variable"
		ast.Inspect(value, (&goFunction{goReader: g, place: at}).visit)
	}
}

// goFunction is the state of the walk through one function.
type goFunction struct {
	*goReader

	place place
	// results are the variables that take the values of "return".
	results []string
	// hasNames says that the results have names in the code.
	hasNames bool
	// hasValues says that a "return" of the function has values.
	hasValues bool
	// loops are the loops over a list that have a label. starts are the places of their first labels, and entries the columns for an entry.
	loops   map[string]*ast.RangeStmt
	starts  map[*ast.RangeStmt]token.Pos
	entries map[*ast.RangeStmt]Column
	jumps   []*ast.BranchStmt
}

func (g *goReader) function(m *module, signature *ast.FuncType, body *ast.BlockStmt) {
	inner := &goFunction{
		goReader: g, place: within(m), results: goResultsOf(m, signature), hasNames: goHasNames(signature),
		loops: map[string]*ast.RangeStmt{}, starts: map[*ast.RangeStmt]token.Pos{}, entries: map[*ast.RangeStmt]Column{},
	}
	ast.Inspect(body, inner.visit)
	inner.countJumps()
	inner.frame(signature, body)
}

// visit reads one part of a function. It gives false if the inner parts need no further visit.
func (g *goFunction) visit(part ast.Node) bool {
	switch part := part.(type) {
	case *ast.FuncLit:
		g.function(g.file.unnamed(g.place.module.name, g.line(part.Pos())), part.Type, part.Body)
		return false
	case *ast.ArrayType, *ast.StructType, *ast.InterfaceType, *ast.FuncType:
		return false
	case *ast.GenDecl:
		// The compiler calculates a constant, so nothing decides when the program runs.
		return part.Tok == token.VAR
	case *ast.BinaryExpr:
		g.operator(part)
	case ast.Stmt:
		g.statement(part)
	default:
		// Each other part only has inner parts.
	}
	return true
}

// operator counts the left part of "&&" and "||". The right part can have another type than the left one, for example an own
// Boolean type and a comparison. So no call has a part as its argument. A comparison before each part counts instead,
// and it fits each Boolean type. The first one counts that the operator is reached, and the second one that the right part is used.
func (g *goFunction) operator(part *ast.BinaryExpr) {
	if part.Op != token.LAND && part.Op != token.LOR {
		return
	}
	comparison := "=="
	if part.Op == token.LOR {
		comparison = "!="
	}
	column := g.file.decision(g.place, g.line(part.Pos()), outcomeReached, outcomeUsed)
	// A program can give "true" another meaning. "0 == 0" always stays the same.
	count := func(column Column) string {
		return fmt.Sprintf("%s.Decide(%s, %d, 0 == 0) %s (0 == 0)", recorder, g.place.module.frame(), column, comparison)
	}
	operator := " " + part.Op.String() + " "
	g.file.wrap(g.offset(part.X.Pos()), g.offset(part.X.End()), count(column)+operator, operator+count(column+1))
}

func (g *goFunction) statement(statement ast.Stmt) {
	switch statement := statement.(type) {
	case *ast.IfStmt:
		g.condition(statement.Cond)
	case *ast.ForStmt:
		if statement.Cond != nil {
			g.condition(statement.Cond)
		}
	case *ast.RangeStmt:
		g.loop(statement)
	case *ast.LabeledStmt:
		g.label(statement)
	case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
		g.multiway(statement)
	default:
		g.exit(statement)
	}
}

func (g *goFunction) condition(condition ast.Expr) {
	column := g.file.condition(g.place, g.line(condition.Pos()))
	g.file.decide(g.place.module, column, g.offset(condition.Pos()), g.offset(condition.End()))
}

// hit counts one outcome at a place where a statement can start.
func (g *goFunction) hit(position token.Pos, column Column) {
	g.file.insert(g.offset(position), " "+g.place.module.hit(column)+"; ")
}

// loop counts the entry before the first label of the loop, because the label must stay next to the loop.
func (g *goFunction) loop(loop *ast.RangeStmt) {
	column := g.file.decision(g.place, g.line(loop.Pos()), outcomeEntered, outcomeNext)
	g.entries[loop] = column
	start, hasLabel := g.starts[loop]
	if !hasLabel {
		start = loop.Pos()
	}
	g.hit(start, column)
	g.hit(loop.Body.Lbrace+1, column+1)
}

// label remembers the label of a loop over a list. A loop can have several labels, and the outer one comes first.
func (g *goFunction) label(label *ast.LabeledStmt) {
	inner := label.Stmt
	for next, isLabel := inner.(*ast.LabeledStmt); isLabel; next, isLabel = inner.(*ast.LabeledStmt) {
		inner = next.Stmt
	}
	loop, isLoop := inner.(*ast.RangeStmt)
	if !isLoop {
		return
	}
	g.loops[label.Label.Name] = loop
	if _, isKnown := g.starts[loop]; !isKnown {
		g.starts[loop] = label.Pos()
	}
}

// countJumps counts an entry for each "goto" to a loop over a list, because it jumps over the call in front of the label.
func (g *goFunction) countJumps() {
	for _, jump := range g.jumps {
		if loop := g.loops[jump.Label.Name]; loop != nil {
			g.hit(jump.Pos(), g.entries[loop])
		}
	}
}

// multiway reads a statement with branches. In a "switch" without a value, each case is a condition.
func (g *goFunction) multiway(statement ast.Stmt) {
	switch statement := statement.(type) {
	case *ast.SwitchStmt:
		if statement.Tag != nil {
			g.branches(statement.Body, true)
			return
		}
		for _, branch := range goBranchesOf(statement.Body) {
			for _, condition := range branch.values {
				g.condition(condition)
			}
		}
	case *ast.TypeSwitchStmt:
		g.branches(statement.Body, true)
	case *ast.SelectStmt:
		g.branches(statement.Body, false)
	default:
		// The caller gives no other statement.
	}
}

// branches adds one outcome for each branch. If the statement can use no branch, a new default branch counts this.
func (g *goFunction) branches(body *ast.BlockStmt, canUseNone bool) {
	all := goBranchesOf(body)
	outcomes := make([]string, 0, len(all)+1)
	for index, branch := range all {
		name := outcomeOfBranch(index)
		if branch.isDefault {
			name, canUseNone = outcomeDefault, false
		}
		outcomes = append(outcomes, name)
	}
	if canUseNone {
		outcomes = append(outcomes, outcomeDefault)
	}
	// "select {}" waits for ever and decides nothing.
	if len(outcomes) == 0 {
		return
	}
	column := g.file.decision(g.place, g.line(body.Pos()), outcomes...)
	for index, branch := range all {
		g.hit(branch.start, column+Column(index))
	}
	if canUseNone {
		separator := "; "
		if len(all) == 0 {
			separator = " "
		}
		g.file.insert(g.offset(body.Rbrace), separator+"default: "+g.place.module.hit(column+Column(len(all)))+" ")
	}
}

// goBranch is one branch of "switch" or "select".
type goBranch struct {
	// values are the values of a "case". A branch of "select" has none.
	values    []ast.Expr
	isDefault bool
	// start is the place after the colon.
	start token.Pos
	body  []ast.Stmt
}

func goBranchesOf(body *ast.BlockStmt) []goBranch {
	all := make([]goBranch, 0, len(body.List))
	for _, statement := range body.List {
		switch branch := statement.(type) {
		case *ast.CaseClause:
			all = append(all, goBranch{branch.List, branch.List == nil, branch.Colon + 1, branch.Body})
		case *ast.CommClause:
			all = append(all, goBranch{nil, branch.Comm == nil, branch.Colon + 1, branch.Body})
		default:
			// The parser gives only branches here.
		}
	}
	return all
}
