package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// Functions outside the module without a side effect. Each other one is reported, so a new one needs a look first.
var (
	purePackages  = []string{"cmp", "errors", "math", "strconv", "strings", "unicode", "unicode/utf8"}
	pureFunctions = []string{
		"bytes.Trim",
		"(*net/http.Cookie).Valid", "(*regexp.Regexp).MatchString", "(time.Time).IsZero",
		"k8s.io/apimachinery/pkg/util/validation.IsDNS1123Label", "k8s.io/apimachinery/pkg/util/validation.IsDNS1123Subdomain",
		"net/http.StatusText", "slices.Contains", "slices.ContainsFunc", "slices.Equal", "slices.IsSorted",
	}
	pureBuiltins = []string{"cap", "len", "max", "min"}
)

// sideEffect gives the first part of an expression that can change something, or nothing.
func (m module) sideEffect(in function, part ast.Node) string {
	for node := range ast.Preorder(part) {
		if effect := m.effectOf(in, node); effect != "" {
			return effect
		}
		for _, target := range writtenBy(node) {
			// A field or an element of an own variable can belong to something outside too.
			if name, isName := target.(*ast.Ident); !isName || !isLocal(in.types, name, part) {
				return "a write to " + types.ExprString(target)
			}
		}
	}
	return ""
}

// effectOf gives the call or the use of a channel in this one part, or nothing. Each other part can only write to something.
func (m module) effectOf(in function, part ast.Node) string {
	switch node := part.(type) {
	case *ast.CallExpr:
		if !m.isPureCall(in, node) {
			return types.ExprString(node.Fun)
		}
	case *ast.UnaryExpr:
		if node.Op == token.ARROW {
			return types.ExprString(node)
		}
	case *ast.SendStmt, *ast.GoStmt:
		return "a channel or a goroutine"
	default:
	}
	return ""
}

func (m module) isPureCall(in function, call *ast.CallExpr) bool {
	if _, isLiteral := ast.Unparen(call.Fun).(*ast.FuncLit); isLiteral || in.types.Types[call.Fun].IsType() {
		// The caller also looks at each part of a literal.
		return true
	}
	if name, isName := ast.Unparen(call.Fun).(*ast.Ident); isName && in.types.Types[call.Fun].IsBuiltin() {
		return slices.Contains(pureBuiltins, name.Name)
	}
	name := nameOf(in.types, call)
	if called, isOwn := m.functions[name]; isOwn {
		return m.isPure(name, called)
	}
	from, short, _ := strings.CutLast(name, ".")
	return slices.Contains(pureFunctions, name) || short != "" && slices.Contains(purePackages, from)
}

// isPure looks into a function of the module. A function that calls itself has only the effects of its other parts.
func (m module) isPure(name string, called function) bool {
	if isPure, isKnown := m.pure[name]; isKnown {
		return isPure
	}
	m.pure[name] = true
	m.pure[name] = m.sideEffect(called, called.declaration.Body) == ""
	return m.pure[name]
}

// writtenBy gives the targets of a statement that writes.
func writtenBy(node ast.Node) []ast.Expr {
	switch statement := node.(type) {
	case *ast.AssignStmt:
		return statement.Lhs
	case *ast.IncDecStmt:
		return []ast.Expr{statement.X}
	case *ast.RangeStmt:
		return slices.DeleteFunc([]ast.Expr{statement.Key, statement.Value}, func(target ast.Expr) bool { return target == nil })
	default:
		return nil
	}
}

// baseOf gives the variable of a target such as a, a.b or a[1].
func baseOf(target ast.Expr) *ast.Ident {
	switch target := ast.Unparen(target).(type) {
	case *ast.Ident:
		return target
	case *ast.SelectorExpr:
		return baseOf(target.X)
	case *ast.IndexExpr:
		return baseOf(target.X)
	case *ast.StarExpr:
		return baseOf(target.X)
	default:
		return nil
	}
}

// isLocal is true if the part itself declares the variable. The name _ has no variable.
func isLocal(info *types.Info, name *ast.Ident, part ast.Node) bool {
	object := info.ObjectOf(name)
	return object == nil || part.Pos() <= object.Pos() && object.Pos() < part.End()
}
