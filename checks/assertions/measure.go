package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// function is one declared function with the types of its package.
type function struct {
	declaration *ast.FuncDecl
	types       *types.Info
}

// module has all functions of a module by their complete names.
type module struct {
	folder    string
	files     *token.FileSet
	functions map[string]function
	pure      map[string]bool
	// marks says which functions of other modules are assertions.
	marks map[string]bool
}

func measure(folder string) (result, error) {
	m := module{folder: folder, files: token.NewFileSet(), functions: map[string]function{}, pure: map[string]bool{}, marks: map[string]bool{}}
	config := packages.Config{
		Dir: folder, Fset: m.files,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports | packages.NeedTypes |
			packages.NeedTypesInfo | packages.NeedSyntax,
	}
	loaded, err := packages.Load(&config, "./...")
	if err != nil {
		return result{}, err
	}
	for _, each := range loaded {
		for _, fault := range each.Errors {
			err = errors.Join(err, fault)
		}
		if _, isForTests := each.Imports["testing"]; !isForTests {
			m.add(each)
		}
	}
	if err != nil {
		return result{}, err
	}
	return m.result(), nil
}

func (m module) add(from *packages.Package) {
	for _, file := range from.Syntax {
		for _, declaration := range file.Decls {
			found, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction || found.Body == nil {
				continue
			}
			if object, isKnown := from.TypesInfo.Defs[found.Name].(*types.Func); isKnown {
				m.functions[object.FullName()] = function{found, from.TypesInfo}
			}
		}
	}
}

func (m module) result() result {
	var found result
	for name, each := range m.functions {
		if m.isAssertion(name) {
			continue
		}
		found.functions++
		assertions := m.assertionsOf(each)
		found.assertions += len(assertions)
		for index, assertion := range assertions {
			if fault := m.faultOf(each, assertion, assertions[:index]); fault != "" {
				place := m.files.Position(assertion.Pos())
				file, err := filepath.Rel(m.folder, place.Filename)
				if err != nil {
					file = place.Filename
				}
				found.faults = append(found.faults, fmt.Sprintf("%s:%d: %s", file, place.Line, fault))
			}
		}
	}
	slices.Sort(found.faults)
	return found
}

func (m module) isAssertion(name string) bool {
	found, isKnown := m.functions[name]
	return isKnown && isMarked(found.declaration)
}

func isMarked(declaration *ast.FuncDecl) bool {
	// mark is the comment of a function that is an assertion.
	const mark = "//assertions:check"
	return declaration.Doc != nil && slices.ContainsFunc(declaration.Doc.List, func(line *ast.Comment) bool { return line.Text == mark })
}

// isAssertionOf also knows the functions of other modules. The types have only the place of such a function,
// so its comment comes from its file.
func (m module) isAssertionOf(called *types.Func) bool {
	name := called.FullName()
	if _, isOwn := m.functions[name]; isOwn {
		return m.isAssertion(name)
	}
	result, isKnown := m.marks[name]
	if !isKnown {
		result = hasMarkAt(m.files.Position(called.Pos()))
		m.marks[name] = result
	}
	return result
}

// hasMarkAt reads the function at a line of a file. A function without a file, e.g. of the compiler, has no mark.
func hasMarkAt(place token.Position) bool {
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, place.Filename, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(parsed.Decls, func(declaration ast.Decl) bool {
		found, isFunction := declaration.(*ast.FuncDecl)
		return isFunction && isMarked(found) && files.Position(found.Name.Pos()).Line == place.Line
	})
}

func (m module) assertionsOf(from function) []*ast.CallExpr {
	var found []*ast.CallExpr
	for node := range ast.Preorder(from.declaration.Body) {
		if call, isCall := node.(*ast.CallExpr); isCall {
			if called := calledBy(from.types, call); called != nil && m.isAssertionOf(called) {
				found = append(found, call)
			}
		}
	}
	return found
}

// calledBy gives the called function, or nil for a function in a variable.
func calledBy(info *types.Info, call *ast.CallExpr) *types.Func {
	var name *ast.Ident
	switch called := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		name = called
	case *ast.SelectorExpr:
		name = called.Sel
	default:
		return nil
	}
	if found, isFunction := info.Uses[name].(*types.Func); isFunction {
		return found.Origin()
	}
	return nil
}

// nameOf gives the complete name of the called function, or nothing for a function in a variable.
func nameOf(info *types.Info, call *ast.CallExpr) string {
	if called := calledBy(info, call); called != nil {
		return called.FullName()
	}
	return ""
}

// faultOf gives the first fault of an assertion, or nothing.
func (m module) faultOf(in function, assertion *ast.CallExpr, earlier []*ast.CallExpr) string {
	if isConstant(in.types, assertion) {
		return "this assertion has always the same result"
	}
	if value := neverNil(in.types, assertion); value != "" {
		return value + " is never nil"
	}
	for _, argument := range assertion.Args {
		if effect := m.sideEffect(in, argument); effect != "" {
			return "this assertion can have a side effect: " + effect
		}
	}
	isSame := func(other *ast.CallExpr) bool {
		return m.testedText(in.types, other) == m.testedText(in.types, assertion) && !isChanged(in, assertion, other)
	}
	if slices.ContainsFunc(earlier, isSame) {
		return "this assertion is the same as an earlier one"
	}
	return ""
}

// isConstant is true if a condition is constant, or if each argument is.
func isConstant(info *types.Info, assertion *ast.CallExpr) bool {
	isCondition := func(argument ast.Expr) bool {
		kind, isBasic := info.TypeOf(argument).Underlying().(*types.Basic)
		return isBasic && kind.Info()&types.IsBoolean != 0 && info.Types[argument].Value != nil
	}
	isVariable := func(argument ast.Expr) bool { return info.Types[argument].Value == nil }
	return len(assertion.Args) > 0 && (slices.ContainsFunc(assertion.Args, isCondition) || !slices.ContainsFunc(assertion.Args, isVariable))
}

// neverNil gives a value whose type has no nil, for a parameter of the type any: such an assertion tests only for nil.
func neverNil(info *types.Info, assertion *ast.CallExpr) string {
	signature, isKnown := info.TypeOf(assertion.Fun).(*types.Signature)
	if !isKnown || signature.Variadic() {
		return ""
	}
	for index, argument := range assertion.Args {
		wanted, isInterface := signature.Params().At(index).Type().Underlying().(*types.Interface)
		if isInterface && wanted.Empty() && !types.AssignableTo(types.Typ[types.UntypedNil], info.TypeOf(argument)) {
			return types.ExprString(argument)
		}
	}
	return ""
}

// testedText is the text of an assertion without its constants, e.g. without the name of the parameter.
func (m module) testedText(info *types.Info, assertion *ast.CallExpr) string {
	texts := []string{m.textOf(assertion.Fun)}
	for _, argument := range assertion.Args {
		if info.Types[argument].Value == nil {
			texts = append(texts, m.textOf(argument))
		}
	}
	return strings.Join(texts, " ")
}

// textOf gives the complete text on one line. types.ExprString leaves out the body of a function.
func (m module) textOf(part ast.Expr) string {
	var text strings.Builder
	if err := printer.Fprint(&text, m.files, part); err != nil {
		return types.ExprString(part)
	}
	return strings.Join(strings.Fields(text.String()), " ")
}

// isChanged is true if the function writes to a variable of the assertion after the earlier one.
func isChanged(in function, assertion, earlier *ast.CallExpr) bool {
	used := map[types.Object]bool{}
	for node := range ast.Preorder(assertion) {
		if name, isName := node.(*ast.Ident); isName {
			used[in.types.Uses[name]] = true
		}
	}
	for node := range ast.Preorder(in.declaration.Body) {
		if node.Pos() < earlier.End() || node.Pos() > assertion.Pos() {
			continue
		}
		for _, target := range writtenBy(node) {
			if name := baseOf(target); name != nil && used[in.types.ObjectOf(name)] {
				return true
			}
		}
	}
	return false
}
