package extractor

import (
	"go/ast"
	"go/token"
	"reflect"
	"strconv"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

type lineOf func(token.Pos) int

func serialisationTagKeys() []string {
	return []string{"json", "yaml", "xml", "db", "bson", "toml"}
}

func serialisationImportRoots() []string {
	return []string{"encoding/json", "encoding/xml", "database/sql"}
}

const yamlImportPrefix = "gopkg.in/yaml"

func buildType(spec *ast.TypeSpec, lineNumber lineOf) dddcheck.Type {
	declared := dddcheck.Type{Name: spec.Name.Name, Kind: dddcheck.KindAlias, Line: lineNumber(spec.Name.Pos())}
	switch typed := spec.Type.(type) {
	case *ast.InterfaceType:
		declared.Kind = dddcheck.KindInterface
	case *ast.StructType:
		declared.Kind = dddcheck.KindStruct
		declared.Fields = buildFields(typed, lineNumber)
		declared.CarriesData = len(declared.Fields) > 0
	}
	return declared
}

func buildFields(structure *ast.StructType, lineNumber lineOf) []dddcheck.Field {
	var fields []dddcheck.Field
	for _, entry := range structure.Fields.List {
		marker := hasSerialisationTag(entry.Tag)
		if len(entry.Names) == 0 {
			name := typeName(entry.Type)
			fields = append(fields, dddcheck.Field{Name: name, Line: lineNumber(entry.Type.Pos()), Public: ast.IsExported(name), SerialisationMarker: marker})
			continue
		}
		for _, name := range entry.Names {
			fields = append(fields, dddcheck.Field{Name: name.Name, Line: lineNumber(name.Pos()), Public: name.IsExported(), SerialisationMarker: marker})
		}
	}
	return fields
}

func hasSerialisationTag(tag *ast.BasicLit) bool {
	if tag == nil {
		return false
	}
	raw, err := strconv.Unquote(tag.Value)
	if err != nil {
		return false
	}
	structTag := reflect.StructTag(raw)
	for _, key := range serialisationTagKeys() {
		if _, present := structTag.Lookup(key); present {
			return true
		}
	}
	return false
}

func typeName(expression ast.Expr) string {
	switch typed := expression.(type) {
	case *ast.Ident:
		return typed.Name
	case *ast.StarExpr:
		return typeName(typed.X)
	case *ast.ParenExpr:
		return typeName(typed.X)
	case *ast.SelectorExpr:
		return typed.Sel.Name
	case *ast.IndexExpr:
		return typeName(typed.X)
	case *ast.IndexListExpr:
		return typeName(typed.X)
	}
	return ""
}

func collectValues(syntax *ast.File, lineNumber lineOf) []dddcheck.Value {
	var values []dddcheck.Value
	for _, declaration := range syntax.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || (general.Tok != token.CONST && general.Tok != token.VAR) {
			continue
		}
		for _, spec := range general.Specs {
			for _, name := range spec.(*ast.ValueSpec).Names {
				if name.Name != "_" {
					values = append(values, dddcheck.Value{Name: name.Name, Line: lineNumber(name.Pos())})
				}
			}
		}
	}
	return values
}

func collectSerialisation(syntax *ast.File, lineNumber lineOf) []dddcheck.SerialisationDependency {
	var dependencies []dddcheck.SerialisationDependency
	for _, entry := range syntax.Imports {
		importPath, err := strconv.Unquote(entry.Path.Value)
		if err == nil && serialisationImport(importPath) {
			dependencies = append(dependencies, dddcheck.SerialisationDependency{Path: importPath, Line: lineNumber(entry.Pos())})
		}
	}
	return dependencies
}

func serialisationImport(importPath string) bool {
	if strings.HasPrefix(importPath, yamlImportPrefix) {
		return true
	}
	for _, root := range serialisationImportRoots() {
		if importPath == root || strings.HasPrefix(importPath, root+"/") {
			return true
		}
	}
	return false
}
