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

func buildType(spec *ast.TypeSpec, current unit) dddcheck.Type {
	declared := dddcheck.Type{Name: spec.Name.Name, Kind: dddcheck.KindAlias, Line: current.lineNumber(spec.Name.Pos())}
	switch typed := spec.Type.(type) {
	case *ast.InterfaceType:
		declared.Kind = dddcheck.KindInterface
	case *ast.StructType:
		declared.Kind = dddcheck.KindStruct
		declared.Fields = buildFields(typed, current)
		declared.CarriesData = len(declared.Fields) > 0
	}
	return declared
}

func buildFields(structure *ast.StructType, current unit) []dddcheck.Field {
	var fields []dddcheck.Field
	for _, entry := range structure.Fields.List {
		shared := dddcheck.Field{
			SerialisationMarker: hasSerialisationTag(entry.Tag),
			RawText:             isRawText(entry.Type),
			Collection:          isCollectionExpression(entry.Type, current.facts().collections),
			Type:                resolveType(entry.Type, current.aliases, current.directory),
			Reaches:             reachedTypes(entry.Type, current.aliases, current.directory),
		}
		if len(entry.Names) == 0 {
			embedded := shared
			embedded.Name = typeName(entry.Type)
			embedded.Line = current.lineNumber(entry.Type.Pos())
			embedded.Public = ast.IsExported(embedded.Name)
			fields = append(fields, embedded)
			continue
		}
		for _, name := range entry.Names {
			named := shared
			named.Name = name.Name
			named.Line = current.lineNumber(name.Pos())
			named.Public = name.IsExported()
			fields = append(fields, named)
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
