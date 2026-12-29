package extractor

import (
	"go/ast"
	"go/token"
	"strconv"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func collectSQL(syntax *ast.File, lineNumber lineOf) []dddcheck.SQLReference {
	literals := stringLiterals(syntax)
	var defined []string
	for _, literal := range literals {
		defined = append(defined, dddcheck.CommonTableExpressions(literal.text)...)
	}
	var references []dddcheck.SQLReference
	for _, literal := range literals {
		if tables := dddcheck.TablesNamed(literal.text, defined); len(tables) > 0 {
			references = append(references, dddcheck.SQLReference{Line: lineNumber(literal.position), Tables: tables})
		}
	}
	return references
}

func collectSQLDecisions(syntax *ast.File, lineNumber lineOf) []dddcheck.SQLDecisionReference {
	var decisions []dddcheck.SQLDecisionReference
	for _, literal := range stringLiterals(syntax) {
		if decision := dddcheck.SQLDecision(literal.text); decision != "" {
			decisions = append(decisions, dddcheck.SQLDecisionReference{Line: lineNumber(literal.position), Decision: decision})
		}
	}
	return decisions
}

type stringLiteral struct {
	text     string
	position token.Pos
}

func stringLiterals(syntax *ast.File) []stringLiteral {
	var literals []stringLiteral
	ast.Inspect(syntax, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.ImportSpec:
			return false
		case *ast.BasicLit:
			if text, err := strconv.Unquote(typed.Value); err == nil && typed.Kind == token.STRING {
				literals = append(literals, stringLiteral{text: text, position: typed.Pos()})
			}
		}
		return true
	})
	return literals
}
