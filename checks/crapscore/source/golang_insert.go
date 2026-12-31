package source

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// goResultsOf gives a variable for each result of a function.
func goResultsOf(m *module, signature *ast.FuncType) []string {
	results := make([]string, signature.Results.NumFields())
	for index := range results {
		results[index] = fmt.Sprintf("crapResult%dx%d", m.number(), index+1)
	}
	return results
}

// goHasNames says that the results have names in the code.
func goHasNames(signature *ast.FuncType) bool {
	return signature.Results.NumFields() > 0 && len(signature.Results.List[0].Names) > 0
}

// frame starts the frame of a call, and completes its path at the end of the body. Call it after the walk through the body.
func (g *goFunction) frame(signature *ast.FuncType, body *ast.BlockStmt) {
	m := g.place.module
	start := fmt.Sprintf(" %s := %s; _ = %s; ", m.frame(), m.enter(), m.frame())
	if g.hasValues && g.hasNames {
		start += g.pointers(signature.Results)
	} else if g.hasValues {
		g.nameResults(signature.Results)
	}
	g.file.start(g.offset(body.Lbrace+1), start)
	// After a statement that never ends, "go vet" refuses each further statement. A function with results always ends with such a statement.
	if len(g.results) == 0 && !goEndsList(body.List) {
		g.file.insert(g.offset(body.Rbrace), "; "+m.call("done", "")+" ")
	}
}

// pointers gives a pointer to each result with a name, because an inner variable can hide the name at the "return".
func (g *goFunction) pointers(results *ast.FieldList) string {
	var addresses []string
	for _, field := range results.List {
		for _, name := range field.Names {
			address := name.Name
			if address == "_" {
				// The text after "_" makes it a name.
				g.file.insert(g.offset(name.End()), g.results[len(addresses)])
				address += g.results[len(addresses)]
			}
			addresses = append(addresses, "&"+address)
		}
	}
	return strings.Join(g.results, ", ") + " := " + strings.Join(addresses, ", ") + "; "
}

// nameResults gives a name to each result without one.
func (g *goFunction) nameResults(results *ast.FieldList) {
	if !results.Opening.IsValid() {
		only := results.List[0].Type
		g.file.wrap(g.offset(only.Pos()), g.offset(only.End()), "("+g.results[0]+" ", ")")
		return
	}
	for index, field := range results.List {
		g.file.insert(g.offset(field.Type.Pos()), g.results[index]+" ")
	}
}

// exit reads the statements that leave the function, or that jump inside it.
func (g *goFunction) exit(statement ast.Stmt) {
	switch statement := statement.(type) {
	case *ast.ReturnStmt:
		g.giveBack(statement)
	case *ast.ExprStmt:
		if call := goPanicOf(statement); call != nil && len(call.Args) == 1 {
			before := fmt.Sprintf("%s.DoneWith(%s, (", recorder, g.place.module.frame())
			g.file.wrap(g.offset(call.Args[0].Pos()), g.offset(call.Args[0].End()), before, "))")
		}
	case *ast.BranchStmt:
		if statement.Tok == token.FALLTHROUGH {
			g.file.refuseUnknown(g.line(statement.Pos()), "fallthrough")
		}
		if statement.Tok == token.GOTO {
			g.jumps = append(g.jumps, statement)
		}
	default:
		// Each other statement goes on to the next one.
	}
}

// giveBack completes the path at a "return". With values, an assignment first evaluates them and gives them the types of the results.
// The word "return" of the code becomes a comment, because it stands before the values, and only insertions are possible.
func (g *goFunction) giveBack(statement *ast.ReturnStmt) {
	done := g.place.module.call("done", "")
	start := g.offset(statement.Pos())
	if len(statement.Results) == 0 || len(g.results) == 0 {
		g.file.insert(start, done+"; ")
		return
	}
	g.hasValues = true
	last := statement.Results[len(statement.Results)-1]
	targets, values := strings.Join(g.results, ", "), ""
	if g.hasNames {
		targets = "*" + strings.Join(g.results, ", *")
		values = " " + targets
	}
	g.file.insert(start, "/*")
	g.file.insert(start+len("return"), "*/{ "+targets+" = ")
	g.file.wrap(g.offset(statement.Results[0].Pos()), g.offset(last.End()), "", "; "+done+"; return"+values+" }")
}

// goPanicOf gives the call if the statement is a direct call of the function "panic" of the language.
func goPanicOf(statement *ast.ExprStmt) *ast.CallExpr {
	call, isCall := statement.X.(*ast.CallExpr)
	if !isCall {
		return nil
	}
	name, isName := ast.Unparen(call.Fun).(*ast.Ident)
	// Obj is nil if the file gives the name no other meaning.
	if !isName || name.Name != "panic" || name.Obj != nil {
		return nil
	}
	return call
}

// goEndsList says that no statement after this list can run, as the Go specification defines it for terminating statements.
func goEndsList(list []ast.Stmt) bool {
	for _, statement := range slices.Backward(list) {
		if _, isEmpty := statement.(*ast.EmptyStmt); !isEmpty {
			return goEnds(statement, "")
		}
	}
	return false
}

// goEnds says that no statement after this one can run. The label is the one of the statement, or empty.
func goEnds(statement ast.Stmt, label string) bool {
	switch statement := statement.(type) {
	case *ast.BlockStmt:
		return goEndsList(statement.List)
	case *ast.LabeledStmt:
		return goEnds(statement.Stmt, statement.Label.Name)
	case *ast.IfStmt:
		return statement.Else != nil && goEndsList(statement.Body.List) && goEnds(statement.Else, "")
	case *ast.ForStmt:
		return statement.Cond == nil && !goHasBreak(statement.Body, label, false)
	default:
		return goEndsBranches(statement, label) || goLeaves(statement)
	}
}

// goEndsBranches is as goEnds, for "switch" and "select".
func goEndsBranches(statement ast.Stmt, label string) bool {
	switch statement := statement.(type) {
	case *ast.SwitchStmt:
		return goEndsEach(statement.Body, label, true)
	case *ast.TypeSwitchStmt:
		return goEndsEach(statement.Body, label, true)
	case *ast.SelectStmt:
		return goEndsEach(statement.Body, label, false)
	default:
		return false
	}
}

// goLeaves says that the statement is a "return", a "goto", or a direct "panic".
func goLeaves(statement ast.Stmt) bool {
	switch statement := statement.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return statement.Tok == token.GOTO
	case *ast.ExprStmt:
		return goPanicOf(statement) != nil
	default:
		return false
	}
}

// goEndsEach says that each branch ends, that one of them always runs, and that no "break" leaves the statement.
func goEndsEach(body *ast.BlockStmt, label string, canUseNone bool) bool {
	for _, branch := range goBranchesOf(body) {
		if !goEndsList(branch.body) {
			return false
		}
		canUseNone = canUseNone && !branch.isDefault
	}
	return !canUseNone && !goHasBreak(body, label, false)
}

// goHasBreak says that a "break" in this part leaves the statement with this label. For an inner loop, "switch", or "select",
// isInner is true: there, a "break" without a label leaves only the inner statement.
func goHasBreak(outer ast.Node, label string, isInner bool) bool {
	found := false
	ast.Inspect(outer, func(part ast.Node) bool {
		if jump, isJump := part.(*ast.BranchStmt); isJump && jump.Tok == token.BREAK {
			found = found || jump.Label == nil && !isInner || jump.Label != nil && jump.Label.Name == label
		}
		if !isInner && goTakesBreak(part) {
			found = found || goHasBreak(part, label, true)
			return false
		}
		_, isFunction := part.(*ast.FuncLit)
		return !isFunction
	})
	return found
}

// goTakesBreak says that a "break" without a label can leave this statement.
func goTakesBreak(part ast.Node) bool {
	switch part.(type) {
	case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
		return true
	default:
		return false
	}
}
