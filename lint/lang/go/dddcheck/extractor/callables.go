package extractor

import (
	"go/ast"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const blankName = "_"

func buildCallable(function *ast.FuncDecl, current unit) dddcheck.Callable {
	calls, closures := collectCalls(function, current)
	callable := dddcheck.Callable{
		Name:         function.Name.Name,
		Line:         current.lineNumber(function.Name.Pos()),
		ReturnedType: returnedLocalType(function.Type.Results, current.facts().types),
		Parameters:   buildParameters(function.Type.Params, current.lineNumber),
		Calls:        calls,
		Closures:     closures,
		Yields:       yieldedType(function.Type.Results, current.facts().types),
		ReturnsError: returnsAnError(function.Type.Results),
	}
	if function.Body != nil {
		callable.Failures, callable.Handoffs, callable.Sets = scanLoading(function, current).results()
	}
	return callable
}

func returnedLocalType(results *ast.FieldList, localTypes map[string]bool) string {
	if results == nil {
		return ""
	}
	for _, result := range results.List {
		if name := baseTypeName(result.Type); localTypes[name] {
			return name
		}
	}
	return ""
}

func baseTypeName(expression ast.Expr) string {
	switch typed := expression.(type) {
	case *ast.ArrayType:
		return baseTypeName(typed.Elt)
	case *ast.Ellipsis:
		return baseTypeName(typed.Elt)
	case *ast.SelectorExpr:
		return ""
	}
	return typeName(expression)
}

func buildParameters(params *ast.FieldList, lineNumber lineOf) []dddcheck.Parameter {
	if params == nil {
		return nil
	}
	var parameters []dddcheck.Parameter
	for _, entry := range params.List {
		rawKind := isRawPrimitive(entry.Type)
		if len(entry.Names) == 0 {
			parameters = append(parameters, dddcheck.Parameter{Name: blankName, Line: lineNumber(entry.Type.Pos()), RawPrimitive: rawKind})
			continue
		}
		for _, name := range entry.Names {
			parameters = append(parameters, dddcheck.Parameter{Name: name.Name, Line: lineNumber(name.Pos()), RawPrimitive: rawKind})
		}
	}
	return parameters
}

func buildMethod(function *ast.FuncDecl, callable dddcheck.Callable, current unit) dddcheck.Method {
	receiver := function.Recv.List[0]
	method := dddcheck.Method{
		Callable:        callable,
		Owner:           typeName(receiver.Type),
		MutatesReceiver: mutatesReceiver(function, receiver),
		Public:          ast.IsExported(function.Name.Name),
		ReturnsNothing:  function.Type.Results == nil || len(function.Type.Results.List) == 0,
		ReturnedFields:  returnedFields(function, receiver),
	}
	method.Assignments, method.OtherStatements = receiverAssignments(function, receiver, current)
	return method
}

func mutatesReceiver(function *ast.FuncDecl, receiver *ast.Field) bool {
	if !isPointerReceiver(receiver.Type) || function.Body == nil {
		return false
	}
	if len(receiver.Names) == 0 || receiver.Names[0].Name == blankName {
		return false
	}
	receiverName := receiver.Names[0].Name
	mutated := false
	ast.Inspect(function.Body, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.AssignStmt:
			for _, target := range typed.Lhs {
				mutated = mutated || writesThrough(target, receiverName)
			}
		case *ast.IncDecStmt:
			mutated = mutated || writesThrough(typed.X, receiverName)
		}
		return !mutated
	})
	return mutated
}

func isPointerReceiver(expression ast.Expr) bool {
	if parenthesised, isParen := expression.(*ast.ParenExpr); isParen {
		return isPointerReceiver(parenthesised.X)
	}
	_, isPointer := expression.(*ast.StarExpr)
	return isPointer
}

func writesThrough(target ast.Expr, receiver string) bool {
	current := target
	unwrapped := false
	for {
		switch typed := current.(type) {
		case *ast.SelectorExpr:
			current = typed.X
		case *ast.IndexExpr:
			current = typed.X
		case *ast.StarExpr:
			current = typed.X
		case *ast.ParenExpr:
			current = typed.X
		case *ast.Ident:
			return unwrapped && typed.Name == receiver
		default:
			return false
		}
		unwrapped = true
	}
}
