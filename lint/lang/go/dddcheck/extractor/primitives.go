package extractor

import "go/ast"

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
