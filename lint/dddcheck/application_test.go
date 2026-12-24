package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func messageFile(typeName string, fields ...dddcheck.Field) dddcheck.File {
	return dddcheck.File{
		Path:  "core/casefile/application/open/message.go",
		Types: []dddcheck.Type{structType(typeName, fields...)},
	}
}

func rawField(name string) dddcheck.Field {
	return dddcheck.Field{Name: name, Line: 5, RawText: true}
}

func TestD10RawIdentityInAMessageIsReported(t *testing.T) {
	names := []string{"ProjectID", "ProjectId", "ProjectIDs", "ProjectIds", "id", "ids", "ID", "IDs"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			got := check(t, contextConfig(), messageFile("Command", rawField(name)))

			assert.Equal(t, []string{"D10-raw-identity:Command." + name}, got)
		})
	}
}

func TestD10AMessageIsATypeWhoseNameEndsWithADeclaredMessageName(t *testing.T) {
	assert.Equal(t, []string{"D10-raw-identity:Query.OwnerID"}, check(t, contextConfig(), messageFile("Query", rawField("OwnerID"))))
	assert.Equal(t, []string{"D10-raw-identity:OpenCommand.OwnerID"}, check(t, contextConfig(), messageFile("OpenCommand", rawField("OwnerID"))))
}

func TestD10DeclaredMessageNamesReplaceTheDefaults(t *testing.T) {
	config := contextConfig()
	config.Messages = []string{"Request"}

	requireNone(t, config, messageFile("Command", rawField("OwnerID")))
	assert.Equal(t, []string{"D10-raw-identity:Request.OwnerID"}, check(t, config, messageFile("Request", rawField("OwnerID"))))
}

func TestD10WhatLooksLikeAnIdentityButIsNotIsLeftAlone(t *testing.T) {
	cases := map[string]dddcheck.File{
		"typed identity":       messageFile("Command", dddcheck.Field{Name: "ProjectID", Line: 5}),
		"other name":           messageFile("Command", rawField("Name")),
		"paid":                 messageFile("Command", rawField("Paid")),
		"valid":                messageFile("Command", rawField("Valid")),
		"width":                messageFile("Command", rawField("Width")),
		"droid":                messageFile("Command", rawField("Droid")),
		"not a message":        messageFile("Result", rawField("ProjectID")),
		"suffix not at end":    messageFile("Commander", rawField("ProjectID")),
		"interface":            {Path: "core/casefile/application/open/message.go", Types: []dddcheck.Type{{Name: "Command", Kind: dddcheck.KindInterface, Line: 3}}},
		"outside the layer":    {Path: "core/casefile/domain/aggregates/message.go", Types: []dddcheck.Type{structType("Command", rawField("ProjectID"))}},
		"infrastructure layer": {Path: "core/casefile/infrastructure/message.go", Types: []dddcheck.Type{structType("Command", rawField("ProjectID"))}},
	}
	for name, file := range cases {
		t.Run(name, func(t *testing.T) {
			requireNone(t, contextConfig(), file)
		})
	}
}

func TestD10IsOffWhenNoApplicationLayerIsDeclared(t *testing.T) {
	config := contextConfig()
	config.Application = nil

	requireNone(t, config, messageFile("Command", rawField("ProjectID")))
}

const queryPackage = "core/casefile/application/list/"

func queryDeclaring(names ...string) dddcheck.File {
	file := dddcheck.File{Path: queryPackage + "types.go"}
	for _, name := range names {
		file.Types = append(file.Types, structType(name))
	}
	return file
}

func TestD11AQueryImportingAggregatesOrRepositoriesIsReported(t *testing.T) {
	got := check(t, contextConfig(),
		queryDeclaring("Query"),
		importing(queryPackage+"handler.go",
			"core/casefile/domain/aggregates/casefile",
			"core/casefile/domain/repositories",
			"core/casefile/domain/valueobjects/casefileid",
			"core/platform/clock",
		),
	)

	assert.Equal(t, []string{
		"D11-query-loads-aggregates:core/casefile/domain/aggregates/casefile",
		"D11-query-loads-aggregates:core/casefile/domain/repositories",
	}, got)
}

func TestD11TheQueryMayBeDeclaredInAnotherFileOfThePackage(t *testing.T) {
	got := check(t, contextConfig(),
		importing(queryPackage+"a_handler.go", "core/casefile/domain/aggregates/casefile"),
		queryDeclaring("Query", "Result"),
	)

	assert.Equal(t, []string{"D11-query-loads-aggregates:core/casefile/domain/aggregates/casefile"}, got)
}

func TestD11APackageThatAlsoDeclaresACommandIsNotAQuery(t *testing.T) {
	requireNone(t, contextConfig(),
		queryDeclaring("Query", "Command"),
		importing(queryPackage+"handler.go", "core/casefile/domain/aggregates/casefile"),
	)
}

func TestD11ACommandPackageMayLoadAggregates(t *testing.T) {
	requireNone(t, contextConfig(),
		queryDeclaring("Command"),
		importing(queryPackage+"handler.go", "core/casefile/domain/aggregates/casefile"),
	)
}

func TestD11APackageWithoutQueryOrCommandIsLeftAlone(t *testing.T) {
	requireNone(t, contextConfig(),
		queryDeclaring("Result"),
		importing(queryPackage+"handler.go", "core/casefile/domain/aggregates/casefile"),
	)
}

func TestD11TheSameNameInAnotherPackageDoesNotMakeAQuery(t *testing.T) {
	requireNone(t, contextConfig(),
		dddcheck.File{Path: "core/casefile/application/other/types.go", Types: []dddcheck.Type{structType("Query")}},
		importing(queryPackage+"handler.go", "core/casefile/domain/aggregates/casefile"),
	)
}

func TestD11OnlyTheApplicationLayerIsChecked(t *testing.T) {
	requireNone(t, contextConfig(),
		dddcheck.File{Path: "core/casefile/infrastructure/finder/types.go", Types: []dddcheck.Type{structType("Query")}},
		importing("core/casefile/infrastructure/finder/finder.go", "core/casefile/domain/aggregates/casefile"),
	)
}

func TestD11IsOffWithoutRoleDirectoriesForAggregatesAndRepositories(t *testing.T) {
	config := contextConfig()
	config.Roles = nil

	requireNone(t, config,
		queryDeclaring("Query"),
		importing(queryPackage+"handler.go", "core/casefile/domain/aggregates/casefile"),
	)
}
