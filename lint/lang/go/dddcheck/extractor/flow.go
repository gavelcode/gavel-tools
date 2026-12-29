package extractor

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const constructorPrefix = "New"

type variables struct {
	types     map[string]dddcheck.TypeRef
	ambiguous map[string]bool
	declared  map[string]bool
	packages  map[string]packageFacts
	aliases   map[string]string
	directory string
}

func newVariables(function *ast.FuncDecl, current unit) *variables {
	scope := &variables{
		types:     map[string]dddcheck.TypeRef{},
		ambiguous: map[string]bool{},
		declared:  map[string]bool{},
		packages:  current.packages,
		aliases:   current.aliases,
		directory: current.directory,
	}
	scope.declareList(function.Recv)
	scope.declareList(function.Type.Params)
	scope.declareList(function.Type.Results)
	ast.Inspect(function.Body, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.FuncLit:
			scope.declareList(typed.Type.Params)
			scope.declareList(typed.Type.Results)
		case *ast.AssignStmt:
			if typed.Tok == token.DEFINE {
				scope.declareAssigned(typed)
			}
		case *ast.ValueSpec:
			scope.declareValues(typed)
		case *ast.RangeStmt:
			if typed.Tok == token.DEFINE {
				scope.declareUnknown(typed.Key)
				scope.declareUnknown(typed.Value)
			}
		}
		return true
	})
	return scope
}

func (scope *variables) declare(variable string, reference dddcheck.TypeRef) {
	if variable == blankName {
		return
	}
	if scope.declared[variable] && scope.types[variable] != reference {
		scope.ambiguous[variable] = true
	}
	scope.declared[variable] = true
	scope.types[variable] = reference
}

func (scope *variables) declareList(list *ast.FieldList) {
	if list == nil {
		return
	}
	for _, entry := range list.List {
		resolved := resolveType(entry.Type, scope.aliases, scope.directory)
		for _, name := range entry.Names {
			scope.declare(name.Name, resolved)
		}
	}
}

func (scope *variables) declareUnknown(expression ast.Expr) {
	if identifier, isIdentifier := expression.(*ast.Ident); isIdentifier {
		scope.declare(identifier.Name, dddcheck.TypeRef{})
	}
}

func (scope *variables) declareAssigned(assign *ast.AssignStmt) {
	for position, target := range assign.Lhs {
		identifier, isIdentifier := target.(*ast.Ident)
		if !isIdentifier {
			continue
		}
		reference := dddcheck.TypeRef{}
		switch {
		case len(assign.Lhs) == len(assign.Rhs):
			reference = scope.typeOf(assign.Rhs[position])
		case position == 0 && len(assign.Rhs) == 1:
			reference = scope.typeOf(assign.Rhs[0])
		}
		scope.declare(identifier.Name, reference)
	}
}

func (scope *variables) declareValues(declaration *ast.ValueSpec) {
	for position, declared := range declaration.Names {
		reference := dddcheck.TypeRef{}
		switch {
		case declaration.Type != nil:
			reference = resolveType(declaration.Type, scope.aliases, scope.directory)
		case len(declaration.Names) == len(declaration.Values):
			reference = scope.typeOf(declaration.Values[position])
		}
		scope.declare(declared.Name, reference)
	}
}

func (scope *variables) typeOf(expression ast.Expr) dddcheck.TypeRef {
	switch typed := expression.(type) {
	case *ast.UnaryExpr:
		if typed.Op == token.AND {
			return scope.typeOf(typed.X)
		}
	case *ast.CompositeLit:
		if typed.Type != nil {
			return resolveType(typed.Type, scope.aliases, scope.directory)
		}
	default:
		return scope.resolve(expression)
	}
	return dddcheck.TypeRef{}
}

func (scope *variables) resolve(expression ast.Expr) dddcheck.TypeRef {
	switch typed := expression.(type) {
	case *ast.Ident:
		if scope.ambiguous[typed.Name] {
			return dddcheck.TypeRef{}
		}
		return scope.types[typed.Name]
	case *ast.ParenExpr:
		return scope.resolve(typed.X)
	case *ast.StarExpr:
		return scope.resolve(typed.X)
	case *ast.SelectorExpr:
		owner := scope.resolve(typed.X)
		return scope.packages[owner.Directory].fields[owner.Name][typed.Sel.Name]
	case *ast.CallExpr:
		return scope.resultOf(typed)
	}
	return dddcheck.TypeRef{}
}

func (scope *variables) resultOf(invocation *ast.CallExpr) dddcheck.TypeRef {
	switch function := invocation.Fun.(type) {
	case *ast.Ident:
		if scope.declared[function.Name] {
			return dddcheck.TypeRef{}
		}
		return scope.packages[scope.directory].results[function.Name]
	case *ast.SelectorExpr:
		qualifier, isIdentifier := function.X.(*ast.Ident)
		if !isIdentifier || scope.declared[qualifier.Name] {
			return dddcheck.TypeRef{}
		}
		importPath, imported := scope.aliases[qualifier.Name]
		typeName, isConstructor := constructedType(function.Sel.Name)
		if imported && isConstructor {
			return dddcheck.TypeRef{Directory: importPath, Name: typeName}
		}
	}
	return dddcheck.TypeRef{}
}

func constructedType(name string) (string, bool) {
	rest, found := strings.CutPrefix(name, constructorPrefix)
	if !found || rest == "" {
		return "", false
	}
	first, _ := utf8.DecodeRuneInString(rest)
	return rest, unicode.IsUpper(first)
}

func (scope *variables) isFunctionOfPackage(name string) bool {
	return !scope.declared[name] && scope.packages[scope.directory].functions[name]
}

func collectCalls(function *ast.FuncDecl, current unit) ([]dddcheck.Call, []dddcheck.Closure) {
	if function.Body == nil {
		return nil, nil
	}
	scope := newVariables(function, current)
	var calls []dddcheck.Call
	var closures []dddcheck.Closure
	inline := map[*ast.FuncLit]bool{}
	scopes := []string{""}
	var opened []bool
	ast.Inspect(function.Body, func(visited ast.Node) bool {
		if visited == nil {
			if last := opened[len(opened)-1]; last {
				scopes = scopes[:len(scopes)-1]
			}
			opened = opened[:len(opened)-1]
			return true
		}
		pushed := false
		switch typed := visited.(type) {
		case *ast.CallExpr:
			if literal, isLiteral := typed.Fun.(*ast.FuncLit); isLiteral {
				inline[literal] = true
			}
			if recorded, isRecorded := recordCall(typed, scope, current, scopes[len(scopes)-1]); isRecorded {
				calls = append(calls, recorded)
			}
		case *ast.FuncLit:
			if !inline[typed] {
				closureName := "func" + strconv.Itoa(len(closures)+1)
				closures = append(closures, dddcheck.Closure{Name: closureName, Line: current.lineNumber(typed.Pos())})
				scopes = append(scopes, closureName)
				pushed = true
			}
		}
		opened = append(opened, pushed)
		return true
	})
	return calls, closures
}

func recordCall(invocation *ast.CallExpr, scope *variables, current unit, closure string) (dddcheck.Call, bool) {
	switch function := invocation.Fun.(type) {
	case *ast.SelectorExpr:
		if receiver := scope.resolve(function.X); receiver.Name != "" {
			return dddcheck.Call{Name: function.Sel.Name, Line: current.lineNumber(function.Sel.Pos()), Receiver: receiver, Closure: closure}, true
		}
	case *ast.Ident:
		if scope.isFunctionOfPackage(function.Name) {
			return dddcheck.Call{Name: function.Name, Line: current.lineNumber(function.Pos()), Plain: true, Closure: closure}, true
		}
	}
	return dddcheck.Call{}, false
}
