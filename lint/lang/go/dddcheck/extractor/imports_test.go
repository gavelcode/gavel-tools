package extractor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
	"github.com/gavelcode/gavel-tools/lint/lang/go/dddcheck/extractor"
)

func TestImportsOfTheModuleAreRelativeToItWithTheirLine(t *testing.T) {
	file := extractIn(t, "core/casefile/application/open/handler.go", `package open

import (
	"fmt"

	"example.test/app/core/iam/application/getuser"
	named "example.test/app/core/casefile/domain/aggregates/casefile"
	_ "example.test/app/core/platform/driver"
	"github.com/other/library"
)

import "example.test/app/core/shared/ids"
`)

	assert.Equal(t, []dddcheck.Import{
		{Path: "core/iam/application/getuser", Line: 6},
		{Path: "core/casefile/domain/aggregates/casefile", Line: 7},
		{Path: "core/platform/driver", Line: 8},
		{Path: "core/shared/ids", Line: 12},
	}, file.Imports)
}

func TestAPathThatOnlyStartsLikeTheModuleIsNotInTheModule(t *testing.T) {
	file := extractIn(t, "core/a/a.go", "package a\n\nimport \"example.test/application/x\"\n")

	assert.Empty(t, file.Imports)
}

func TestWithoutAModulePrefixEveryImportIsKeptAsWritten(t *testing.T) {
	files, failures := extractor.Extract("", []extractor.Source{{Path: "core/a/a.go", Content: []byte("package a\n\nimport (\n\t\"fmt\"\n\t\"core/iam/x\"\n)\n")}})

	assert.Empty(t, failures)
	assert.Equal(t, []dddcheck.Import{{Path: "fmt", Line: 4}, {Path: "core/iam/x", Line: 5}}, files[0].Imports)
}

func TestSQLInAStringLiteralNamesItsTablesAtTheLineWhereTheLiteralStarts(t *testing.T) {
	file := extractIn(t, "core/casefile/infrastructure/repository/repository.go", "package repository\n\n"+
		"const find = \"SELECT id FROM casefiles WHERE id = $1\"\n\n"+
		"func list() string {\n\treturn `\n\t\tSELECT c.id\n\t\tFROM casefiles c\n\t\tJOIN iam_users u ON u.id = c.owner\n\t`\n}\n")

	assert.Equal(t, []dddcheck.SQLReference{
		{Line: 3, Tables: []string{"casefiles"}},
		{Line: 6, Tables: []string{"casefiles", "iam_users"}},
	}, file.SQL)
}

func TestStringsThatAreNotSQLAreNotReported(t *testing.T) {
	file := extractIn(t, "core/casefile/infrastructure/repository/repository.go", `package repository

import "encoding/json"

type Row struct {
	Name string `+"`db:\"from\"`"+`
}

func message() []string {
	return []string{"could not read from the queue", "SELECT 1", "casefiles", "SELECT id FROM " + "x"}
}
`)

	assert.Empty(t, file.SQL)
}

func TestAFragmentOfSQLInUppercaseIsSeen(t *testing.T) {
	file := extractIn(t, "core/casefile/infrastructure/repository/repository.go", "package repository\n\nfunc query(columns string) string {\n\treturn \"SELECT \" + columns + \" FROM casefiles WHERE id = $1\"\n}\n\nconst tail = \" FROM evidences WHERE id = $1\"\n")

	assert.Equal(t, []dddcheck.SQLReference{
		{Line: 4, Tables: []string{"casefiles"}},
		{Line: 7, Tables: []string{"evidences"}},
	}, file.SQL)
}

func TestTheExtractionDoesNotDependOnTheOrderOfTheSources(t *testing.T) {
	first := extractor.Source{Path: "core/casefile/domain/aggregates/a/a.go", Content: []byte("package a\n\ntype A struct{ items []string }\n\nfunc (a A) Items() []string { return a.items }\n")}
	second := extractor.Source{Path: "core/casefile/domain/aggregates/a/b.go", Content: []byte("package a\n\nfunc NewA() A { return A{} }\n")}

	forward := extractPackage(t, first, second)
	backward := extractPackage(t, second, first)

	assert.Equal(t, forward[0], backward[1])
	assert.Equal(t, forward[1], backward[0])
}

func TestAQueryNamedInAnotherLiteralOfTheFileIsNotATable(t *testing.T) {
	file := extractIn(t, "core/casefile/infrastructure/repository/repository.go", "package repository\n\n"+
		"const (\n\tprefix = \"WITH latest AS (SELECT id FROM casefiles c)\"\n\n"+
		"\tverdicts = \"SELECT l.id FROM latest l JOIN rulings r ON r.casefile_id = l.id\"\n)\n")

	assert.Equal(t, []dddcheck.SQLReference{
		{Line: 4, Tables: []string{"casefiles"}},
		{Line: 6, Tables: []string{"rulings"}},
	}, file.SQL)
}
