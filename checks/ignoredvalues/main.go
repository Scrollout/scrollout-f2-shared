// Command ignoredvalues finds each call whose result nobody uses. errcheck does this only for errors.
// It has no exception for generated code.
// Run it with: go vet -vettool=<this program> ./...
package main

import (
	"go/ast"
	"reflect"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/unitchecker"
)

func analyzer() *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "ignoredvalues",
		Doc:  "finds each call whose result is ignored without _ =",
		Run:  run,
		// No other check needs a result.
		ResultType: reflect.TypeFor[struct{}](),
	}
}

func main() { unitchecker.Main(analyzer()) }

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		for node := range ast.Preorder(file) {
			call := callOf(node)
			if call != nil && !pass.TypesInfo.Types[call].IsVoid() {
				pass.Reportf(call.Pos(), "the result of this call is ignored: write _ = before it")
			}
		}
	}
	return struct{}{}, nil
}

// callOf gives the call of a statement that cannot use a result, or nil.
func callOf(node ast.Node) *ast.CallExpr {
	switch statement := node.(type) {
	case *ast.DeferStmt:
		return statement.Call
	case *ast.GoStmt:
		return statement.Call
	case *ast.ExprStmt:
		// The other expression is a receive from a channel, which only waits.
		call, _ := ast.Unparen(statement.X).(*ast.CallExpr)
		return call
	default:
		return nil
	}
}
