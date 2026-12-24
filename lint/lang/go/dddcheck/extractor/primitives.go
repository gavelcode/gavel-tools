package extractor

import (
	"go/ast"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func rawPrimitiveNames() map[string]bool {
	names := map[string]bool{}
	for _, primitive := range []string{
		"string", "bool", "byte", "rune",
		"int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
		"float32", "float64",
	} {
		names[primitive] = true
	}
	return names
}

var rawNames = rawPrimitiveNames()

func isRawPrimitive(expression ast.Expr) bool {
	switch typed := expression.(type) {
	case *ast.Ident:
		return rawNames[typed.Name]
	case *ast.StarExpr:
		return isRawPrimitive(typed.X)
	case *ast.ArrayType:
		return isRawPrimitive(typed.Elt)
	case *ast.Ellipsis:
		return isRawPrimitive(typed.Elt)
	case *ast.ParenExpr:
		return isRawPrimitive(typed.X)
	}
	return false
}

func isRawText(expression ast.Expr) bool {
	switch typed := expression.(type) {
	case *ast.Ident:
		return typed.Name == "string"
	case *ast.StarExpr:
		return isRawText(typed.X)
	case *ast.ArrayType:
		return isRawText(typed.Elt)
	case *ast.Ellipsis:
		return isRawText(typed.Elt)
	case *ast.ParenExpr:
		return isRawText(typed.X)
	case *ast.MapType:
		return isRawText(typed.Key) || isRawText(typed.Value)
	}
	return false
}

func isCollectionExpression(expression ast.Expr, aliases map[string]bool) bool {
	switch typed := expression.(type) {
	case *ast.ArrayType:
		return typed.Len == nil
	case *ast.MapType:
		return true
	case *ast.Ident:
		return aliases[typed.Name]
	case *ast.ParenExpr:
		return isCollectionExpression(typed.X, aliases)
	}
	return false
}

func builtinTypeNames() map[string]bool {
	names := map[string]bool{"error": true, "any": true, "comparable": true, "complex64": true, "complex128": true}
	for name := range rawNames {
		names[name] = true
	}
	return names
}

var builtinNames = builtinTypeNames()

func resolveType(expression ast.Expr, aliases map[string]string, directory string) dddcheck.TypeRef {
	switch typed := expression.(type) {
	case *ast.Ident:
		if builtinNames[typed.Name] {
			return dddcheck.TypeRef{}
		}
		return dddcheck.TypeRef{Directory: directory, Name: typed.Name}
	case *ast.StarExpr:
		return resolveType(typed.X, aliases, directory)
	case *ast.ParenExpr:
		return resolveType(typed.X, aliases, directory)
	case *ast.IndexExpr:
		return resolveType(typed.X, aliases, directory)
	case *ast.IndexListExpr:
		return resolveType(typed.X, aliases, directory)
	case *ast.SelectorExpr:
		return qualifiedType(typed, aliases)
	}
	return dddcheck.TypeRef{}
}

func qualifiedType(selector *ast.SelectorExpr, aliases map[string]string) dddcheck.TypeRef {
	qualifier, isIdentifier := selector.X.(*ast.Ident)
	if !isIdentifier {
		return dddcheck.TypeRef{}
	}
	importPath, imported := aliases[qualifier.Name]
	if !imported {
		return dddcheck.TypeRef{}
	}
	return dddcheck.TypeRef{Directory: importPath, Name: selector.Sel.Name}
}

func wrappedType(expression ast.Expr) (ast.Expr, bool) {
	switch typed := expression.(type) {
	case *ast.StarExpr:
		return typed.X, true
	case *ast.ParenExpr:
		return typed.X, true
	case *ast.ArrayType:
		return typed.Elt, true
	case *ast.Ellipsis:
		return typed.Elt, true
	}
	return nil, false
}

func reachedTypes(expression ast.Expr, aliases map[string]string, directory string) []dddcheck.TypeRef {
	if inner, wrapped := wrappedType(expression); wrapped {
		return reachedTypes(inner, aliases, directory)
	}
	switch typed := expression.(type) {
	case *ast.Ident, *ast.SelectorExpr:
		if named := resolveType(typed, aliases, directory); named != (dddcheck.TypeRef{}) {
			return []dddcheck.TypeRef{named}
		}
	case *ast.MapType:
		return append(reachedTypes(typed.Key, aliases, directory), reachedTypes(typed.Value, aliases, directory)...)
	case *ast.IndexExpr:
		return append(reachedTypes(typed.X, aliases, directory), reachedTypes(typed.Index, aliases, directory)...)
	case *ast.IndexListExpr:
		reached := reachedTypes(typed.X, aliases, directory)
		for _, argument := range typed.Indices {
			reached = append(reached, reachedTypes(argument, aliases, directory)...)
		}
		return reached
	}
	return nil
}
