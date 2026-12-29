package extractor

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

type Source struct {
	Path    string
	Content []byte
}

type parsedSource struct {
	path    string
	syntax  *ast.File
	fileSet *token.FileSet
}

func Extract(modulePath string, sources []Source) ([]dddcheck.File, []error) {
	parsed, failures := parseAll(sources)
	packages := collectPackages(parsed, modulePath)
	files := make([]dddcheck.File, 0, len(parsed))
	for _, source := range parsed {
		files = append(files, buildFile(newUnit(source, modulePath, packages)))
	}
	return files, failures
}

func parseAll(sources []Source) ([]parsedSource, []error) {
	var parsed []parsedSource
	var failures []error
	for _, source := range sources {
		if strings.HasSuffix(source.Path, "_test.go") {
			continue
		}
		fileSet := token.NewFileSet()
		syntax, err := parser.ParseFile(fileSet, source.Path, source.Content, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			failures = append(failures, fmt.Errorf("could not analyze %s: %w", source.Path, err))
			continue
		}
		if ast.IsGenerated(syntax) {
			continue
		}
		parsed = append(parsed, parsedSource{path: source.Path, syntax: syntax, fileSet: fileSet})
	}
	return parsed, failures
}

func directoryOf(filePath string) string {
	return path.Dir(strings.ReplaceAll(filePath, "\\", "/"))
}

func typeSpecs(syntax *ast.File) []*ast.TypeSpec {
	var specs []*ast.TypeSpec
	for _, declaration := range syntax.Decls {
		general, isGeneral := declaration.(*ast.GenDecl)
		if !isGeneral || general.Tok != token.TYPE {
			continue
		}
		for _, spec := range general.Specs {
			specs = append(specs, spec.(*ast.TypeSpec))
		}
	}
	return specs
}

func buildFile(current unit) dddcheck.File {
	source := current.source
	extracted := dddcheck.File{Path: source.path}
	for _, spec := range typeSpecs(source.syntax) {
		extracted.Types = append(extracted.Types, buildType(spec, current))
	}
	extracted.Values = collectValues(source.syntax, current.lineNumber)
	extracted.Serialisation = collectSerialisation(source.syntax, current.lineNumber)
	extracted.Imports = collectImports(source.syntax, current)
	extracted.SQL = collectSQL(source.syntax, current.lineNumber)
	extracted.SQLDecisions = collectSQLDecisions(source.syntax, current.lineNumber)
	for _, declaration := range source.syntax.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction {
			continue
		}
		callable := buildCallable(function, current)
		if function.Recv == nil {
			extracted.Functions = append(extracted.Functions, dddcheck.Function{Callable: callable, Public: ast.IsExported(function.Name.Name)})
			continue
		}
		extracted.Methods = append(extracted.Methods, buildMethod(function, callable, current))
	}
	return extracted
}
