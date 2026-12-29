package extractor

import (
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

type packageFacts struct {
	types       map[string]bool
	collections map[string]bool
	constants   map[string]bool
	fields      map[string]map[string]dddcheck.TypeRef
	functions   map[string]bool
	results     map[string]dddcheck.TypeRef
	errorOnly   map[string]bool
	lastError   map[string]bool
}

type unit struct {
	source    parsedSource
	module    string
	directory string
	aliases   map[string]string
	packages  map[string]packageFacts
}

func newUnit(source parsedSource, modulePath string, packages map[string]packageFacts) unit {
	return unit{
		source:    source,
		module:    modulePath,
		directory: directoryOf(source.path),
		aliases:   importAliases(source.syntax, modulePath),
		packages:  packages,
	}
}

func (current unit) lineNumber(position token.Pos) int {
	return current.source.fileSet.Position(position).Line
}

func (current unit) facts() packageFacts {
	return current.packages[current.directory]
}

func collectPackages(parsed []parsedSource, modulePath string) map[string]packageFacts {
	packages := map[string]packageFacts{}
	for _, source := range parsed {
		directory := directoryOf(source.path)
		facts, known := packages[directory]
		if !known {
			facts = packageFacts{
				types:       map[string]bool{},
				collections: map[string]bool{},
				constants:   map[string]bool{},
				fields:      map[string]map[string]dddcheck.TypeRef{},
				functions:   map[string]bool{},
				results:     map[string]dddcheck.TypeRef{},
				errorOnly:   map[string]bool{},
				lastError:   map[string]bool{},
			}
			packages[directory] = facts
		}
		aliases := importAliases(source.syntax, modulePath)
		for _, declared := range typeSpecs(source.syntax) {
			facts.types[declared.Name.Name] = true
			if isCollectionExpression(declared.Type, nil) {
				facts.collections[declared.Name.Name] = true
			}
			if structure, isStruct := declared.Type.(*ast.StructType); isStruct {
				facts.fields[declared.Name.Name] = fieldTypes(structure, aliases, directory)
			}
		}
		for _, name := range constantNames(source.syntax) {
			facts.constants[name] = true
		}
		for _, declaration := range source.syntax.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			if !isFunction {
				continue
			}
			if function.Recv == nil {
				facts.functions[function.Name.Name] = true
				facts.results[function.Name.Name] = firstResult(function, aliases, directory)
				facts.errorOnly[function.Name.Name] = returnsOnlyAnError(function)
				facts.lastError[function.Name.Name] = returnsAnError(function.Type.Results)
				continue
			}
			key := typeName(function.Recv.List[0].Type) + "." + function.Name.Name
			facts.errorOnly[key] = returnsOnlyAnError(function)
			facts.lastError[key] = returnsAnError(function.Type.Results)
		}
	}
	return packages
}

func returnsOnlyAnError(function *ast.FuncDecl) bool {
	results := function.Type.Results
	return results != nil && len(results.List) == 1 && len(results.List[0].Names) <= 1 && returnsAnError(results)
}

func firstResult(function *ast.FuncDecl, aliases map[string]string, directory string) dddcheck.TypeRef {
	if function.Type.Results == nil || len(function.Type.Results.List) == 0 {
		return dddcheck.TypeRef{}
	}
	return resolveType(function.Type.Results.List[0].Type, aliases, directory)
}

func fieldTypes(structure *ast.StructType, aliases map[string]string, directory string) map[string]dddcheck.TypeRef {
	types := map[string]dddcheck.TypeRef{}
	for _, entry := range structure.Fields.List {
		resolved := resolveType(entry.Type, aliases, directory)
		if len(entry.Names) == 0 {
			types[typeName(entry.Type)] = resolved
		}
		for _, name := range entry.Names {
			types[name.Name] = resolved
		}
	}
	return types
}

func constantNames(syntax *ast.File) []string {
	var names []string
	for _, declaration := range syntax.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.CONST {
			continue
		}
		for _, spec := range general.Specs {
			for _, name := range spec.(*ast.ValueSpec).Names {
				names = append(names, name.Name)
			}
		}
	}
	return names
}

var versionSegment = regexp.MustCompile(`^v[0-9]+$`)

func relativeToModule(importPath, modulePath string) (string, bool) {
	if modulePath == "" {
		return importPath, true
	}
	return strings.CutPrefix(importPath, modulePath+"/")
}

func importAliases(syntax *ast.File, modulePath string) map[string]string {
	aliases := map[string]string{}
	for _, entry := range syntax.Imports {
		importPath, err := strconv.Unquote(entry.Path.Value)
		if err != nil {
			continue
		}
		alias := defaultAlias(importPath)
		if entry.Name != nil {
			alias = entry.Name.Name
		}
		if alias == blankName || alias == "." {
			continue
		}
		if relative, internal := relativeToModule(importPath, modulePath); internal {
			importPath = relative
		}
		aliases[alias] = importPath
	}
	return aliases
}

func defaultAlias(importPath string) string {
	segments := strings.Split(importPath, "/")
	last := segments[len(segments)-1]
	if versionSegment.MatchString(last) && len(segments) > 1 {
		return segments[len(segments)-2]
	}
	return last
}

func collectImports(syntax *ast.File, current unit) []dddcheck.Import {
	var imports []dddcheck.Import
	for _, entry := range syntax.Imports {
		importPath, err := strconv.Unquote(entry.Path.Value)
		if err != nil {
			continue
		}
		if relative, internal := relativeToModule(importPath, current.module); internal && relative != "" {
			imports = append(imports, dddcheck.Import{Path: relative, Line: current.lineNumber(entry.Path.Pos())})
		}
	}
	return imports
}
