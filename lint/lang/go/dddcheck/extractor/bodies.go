package extractor

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func receiverName(receiver *ast.Field) string {
	if len(receiver.Names) == 0 || receiver.Names[0].Name == blankName {
		return ""
	}
	return receiver.Names[0].Name
}

func receiverAssignments(function *ast.FuncDecl, receiver *ast.Field, current unit) ([]dddcheck.Assignment, int) {
	if function.Body == nil {
		return nil, 0
	}
	receiverIdent := receiverName(receiver)
	if receiverIdent == "" || !isPointerReceiver(receiver.Type) {
		return nil, len(function.Body.List)
	}
	parameters := parameterNames(function)
	var assignments []dddcheck.Assignment
	other := 0
	for _, statement := range function.Body.List {
		recorded, isAssignment := assignmentsOf(statement, receiverIdent, parameters, current)
		if !isAssignment {
			other++
			continue
		}
		assignments = append(assignments, recorded...)
	}
	return assignments, other
}

func parameterNames(function *ast.FuncDecl) map[string]bool {
	names := map[string]bool{}
	if function.Type.Params == nil {
		return names
	}
	for _, entry := range function.Type.Params.List {
		for _, name := range entry.Names {
			names[name.Name] = true
		}
	}
	return names
}

func assignmentsOf(statement ast.Stmt, receiver string, parameters map[string]bool, current unit) ([]dddcheck.Assignment, bool) {
	assign, isAssign := statement.(*ast.AssignStmt)
	if !isAssign || assign.Tok != token.ASSIGN {
		return nil, false
	}
	paired := len(assign.Lhs) == len(assign.Rhs)
	var recorded []dddcheck.Assignment
	for index, target := range assign.Lhs {
		field, onReceiver := receiverField(target, receiver)
		if !onReceiver {
			return nil, false
		}
		source := dddcheck.AssignedFromOther
		if paired {
			source = assignedFrom(assign.Rhs[index], parameters, current.facts().constants)
		}
		recorded = append(recorded, dddcheck.Assignment{Field: field, Line: current.lineNumber(target.Pos()), From: source})
	}
	return recorded, true
}

func receiverField(target ast.Expr, receiver string) (string, bool) {
	current := target
	for {
		switch typed := current.(type) {
		case *ast.SelectorExpr:
			if base, isIdentifier := typed.X.(*ast.Ident); isIdentifier {
				return typed.Sel.Name, base.Name == receiver
			}
			current = typed.X
		case *ast.IndexExpr:
			current = typed.X
		case *ast.StarExpr:
			current = typed.X
		case *ast.ParenExpr:
			current = typed.X
		default:
			return "", false
		}
	}
}

func assignedFrom(value ast.Expr, parameters, constants map[string]bool) dddcheck.AssignedFrom {
	switch typed := value.(type) {
	case *ast.BasicLit:
		return dddcheck.AssignedFromConstant
	case *ast.UnaryExpr:
		if _, isLiteral := typed.X.(*ast.BasicLit); isLiteral && (typed.Op == token.SUB || typed.Op == token.ADD) {
			return dddcheck.AssignedFromConstant
		}
	case *ast.Ident:
		return identifierSource(typed.Name, parameters, constants)
	}
	return dddcheck.AssignedFromOther
}

func identifierSource(name string, parameters, constants map[string]bool) dddcheck.AssignedFrom {
	switch {
	case parameters[name]:
		return dddcheck.AssignedFromParameter
	case name == "true" || name == "false" || constants[name]:
		return dddcheck.AssignedFromConstant
	}
	return dddcheck.AssignedFromOther
}

func returnedFields(function *ast.FuncDecl, receiver *ast.Field) []string {
	receiverIdent := receiverName(receiver)
	if receiverIdent == "" || function.Body == nil {
		return nil
	}
	var fields []string
	ast.Inspect(function.Body, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			for _, result := range typed.Results {
				if field, isField := receiverFieldOf(result, receiverIdent); isField && !slices.Contains(fields, field) {
					fields = append(fields, field)
				}
			}
		}
		return true
	})
	return fields
}

func receiverFieldOf(expression ast.Expr, receiver string) (string, bool) {
	selector, isSelector := expression.(*ast.SelectorExpr)
	if !isSelector {
		return "", false
	}
	base, isIdentifier := selector.X.(*ast.Ident)
	if !isIdentifier || base.Name != receiver {
		return "", false
	}
	return selector.Sel.Name, true
}

func collectCalls(function *ast.FuncDecl, current unit) []dddcheck.Call {
	if function.Body == nil {
		return nil
	}
	scope := callScope(function, current)
	var calls []dddcheck.Call
	ast.Inspect(function.Body, func(node ast.Node) bool {
		invocation, isCall := node.(*ast.CallExpr)
		if !isCall {
			return true
		}
		selector, isSelector := invocation.Fun.(*ast.SelectorExpr)
		if !isSelector {
			return true
		}
		if receiver := scope.resolve(selector.X); receiver.Name != "" {
			calls = append(calls, dddcheck.Call{Name: selector.Sel.Name, Line: current.lineNumber(selector.Sel.Pos()), Receiver: receiver})
		}
		return true
	})
	return calls
}

type variables struct {
	types    map[string]dddcheck.TypeRef
	packages map[string]packageFacts
}

func callScope(function *ast.FuncDecl, current unit) variables {
	scope := variables{types: map[string]dddcheck.TypeRef{}, packages: current.packages}
	declare := func(list *ast.FieldList) {
		if list == nil {
			return
		}
		for _, entry := range list.List {
			resolved := resolveType(entry.Type, current.aliases, current.directory)
			for _, name := range entry.Names {
				scope.types[name.Name] = resolved
			}
		}
	}
	declare(function.Recv)
	declare(function.Type.Params)
	declare(function.Type.Results)
	return scope
}

func (scope variables) resolve(expression ast.Expr) dddcheck.TypeRef {
	switch typed := expression.(type) {
	case *ast.Ident:
		return scope.types[typed.Name]
	case *ast.ParenExpr:
		return scope.resolve(typed.X)
	case *ast.StarExpr:
		return scope.resolve(typed.X)
	case *ast.SelectorExpr:
		owner := scope.resolve(typed.X)
		return scope.packages[owner.Directory].fields[owner.Name][typed.Sel.Name]
	}
	return dddcheck.TypeRef{}
}
