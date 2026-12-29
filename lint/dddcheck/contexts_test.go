package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func TestD12AContextImportingAnotherContextIsReported(t *testing.T) {
	cases := map[string]string{
		"core/casefile/domain/aggregates/casefile/casefile.go":  "core/iam/domain/services/ruleset",
		"core/casefile/application/open/handler.go":             "core/iam/application/getuser",
		"core/casefile/infrastructure/repository/repository.go": "core/iam/infrastructure/userstore",
		"core/casefile/infrastructure/repository/more.go":       "core/iam/domain/aggregates/user",
		"core/iam/application/register/handler.go":              "core/casefile/domain/aggregates/casefile",
		"core/casefile/userinterface/handler.go":                "core/iam/application/getuser",
	}
	for filePath, target := range cases {
		t.Run(filePath, func(t *testing.T) {
			got := check(t, contextConfig(), importing(filePath, target))

			assert.Equal(t, []string{"D12-foreign-context:" + target}, got)
		})
	}
}

func TestD12TheInfrastructureOfAContextMayAskTheApplicationOfAnother(t *testing.T) {
	requireNone(t, contextConfig(),
		importing("core/casefile/infrastructure/users/users.go", "core/iam/application/getuser", "core/iam/application"),
	)
}

func TestD12APublishedPackageMayBeImportedFromAnywhere(t *testing.T) {
	requireNone(t, contextConfig(),
		importing("core/casefile/domain/aggregates/casefile/casefile.go", "core/iam/domain/valueobjects/userid"),
		importing("core/casefile/application/open/handler.go", "core/iam/domain/valueobjects/userid"),
	)
}

func TestD12WhatIsNotAnotherContextIsLeftAlone(t *testing.T) {
	requireNone(t, contextConfig(),
		importing("core/casefile/domain/aggregates/casefile/casefile.go", "core/casefile/domain/valueobjects/casefileid", "core/shared/ids", "core/platform/clock", "database/sql"),
		importing("core/shared/ids/ids.go", "core/iam/domain/aggregates/user"),
		importing("apps/cli/main.go", "core/iam/domain/aggregates/user"),
	)
}

func TestD12TheMessageNamesBothContextsAndTheDoor(t *testing.T) {
	found := dddcheckFindings(contextConfig(), importing("core/casefile/application/open/handler.go", "core/iam/domain/aggregates/user"))

	assert.Contains(t, found[0].Message, "casefile")
	assert.Contains(t, found[0].Message, "iam")
	assert.Contains(t, found[0].Message, "application")
	assert.Equal(t, 3, found[0].Line)
}

func TestD12IsOffWithoutContexts(t *testing.T) {
	config := contextConfig()
	config.Contexts = nil

	requireNone(t, config, importing("core/casefile/application/open/handler.go", "core/iam/domain/aggregates/user"))
}

func TestD12TheMostSpecificContextOwnsAPath(t *testing.T) {
	config := contextConfig()
	config.Contexts = append(config.Contexts, contextOf("casefile-reports", "core/casefile/reports/..."))

	got := check(t, config, importing("core/casefile/reports/report.go", "core/casefile/domain/aggregates/casefile"))

	assert.Equal(t, []string{"D12-foreign-context:core/casefile/domain/aggregates/casefile"}, got)
}

func TestD12APathClaimedEquallyByTwoContextsIsReportedNotChosen(t *testing.T) {
	config := contextConfig()
	config.Contexts = append(config.Contexts, contextOf("audit", "core/**/audit/..."))
	config.Contexts = append(config.Contexts, contextOf("billing", "core/billing/..."))

	own := dddcheckFindings(config, dddcheck.File{Path: "core/billing/audit/audit.go"})
	imported := dddcheckFindings(config, importing("core/iam/application/register/handler.go", "core/billing/audit"))

	require.Len(t, own, 1)
	assert.Equal(t, dddcheck.RuleForeignContext, own[0].Rule)
	assert.Equal(t, 1, own[0].Line)
	assert.Contains(t, own[0].Message, "audit (core/**/audit/...) and billing (core/billing/...)")
	require.Len(t, imported, 1)
	assert.Equal(t, 3, imported[0].Line)
	assert.Contains(t, imported[0].Message, "audit (core/**/audit/...) and billing (core/billing/...)")
}

func TestD13SharedCodeImportingAContextIsReported(t *testing.T) {
	got := check(t, contextConfig(), importing("core/platform/http/router.go",
		"core/casefile/application/open",
		"core/iam/domain/valueobjects/userid",
		"core/platform/clock",
		"net/http",
	))

	assert.Equal(t, []string{
		"D13-context-in-shared-code:core/casefile/application/open",
		"D13-context-in-shared-code:core/iam/domain/valueobjects/userid",
	}, got)
}

func TestD13CodeOutsideTheContextFreeAreaMayImportContexts(t *testing.T) {
	requireNone(t, contextConfig(), importing("core/shared/wiring.go", "core/casefile/application/open"))
}

func TestD13IsOffWithoutContextFreePatterns(t *testing.T) {
	config := contextConfig()
	config.ContextFree = nil

	requireNone(t, config, importing("core/platform/http/router.go", "core/casefile/application/open"))
}

func TestD14ATableOfAnotherContextIsReported(t *testing.T) {
	got := check(t, contextConfig(), queryingSQL("core/casefile/infrastructure/repository/repository.go", "casefiles", "iam_users"))

	assert.Equal(t, []string{"D14-foreign-table:iam_users"}, got)
}

func TestD14ATableNobodyDeclaresIsReportedWhenSomeContextDeclaresTables(t *testing.T) {
	got := check(t, contextConfig(), queryingSQL("core/casefile/infrastructure/repository/repository.go", "mystery"))

	assert.Equal(t, []string{"D14-foreign-table:mystery"}, got)
}

func TestD14TheMessageSaysWhoOwnsTheTable(t *testing.T) {
	foreign := dddcheckFindings(contextConfig(), queryingSQL("core/casefile/infrastructure/repository/repository.go", "iam_users"))
	unowned := dddcheckFindings(contextConfig(), queryingSQL("core/casefile/infrastructure/repository/repository.go", "mystery"))

	assert.Contains(t, foreign[0].Message, "iam")
	assert.Contains(t, foreign[0].Message, "casefile")
	assert.Contains(t, unowned[0].Message, "declare")
	assert.Equal(t, 9, foreign[0].Line)
}

func TestD14OwnTablesAreFine(t *testing.T) {
	requireNone(t, contextConfig(), queryingSQL("core/casefile/infrastructure/repository/repository.go", "casefiles", "evidences"))
}

func TestD14QualifiedAndQuotedNamesAreCompared(t *testing.T) {
	got := check(t, contextConfig(), queryingSQL("core/casefile/infrastructure/repository/repository.go", "public.IAM_USERS", `"Casefiles"`))

	assert.Equal(t, []string{"D14-foreign-table:iam_users"}, got)
}

func TestD14WithoutDeclaredTablesNothingIsUnowned(t *testing.T) {
	config := contextConfig()
	config.Contexts[0].Tables = nil
	config.Contexts[1].Tables = nil

	requireNone(t, config, queryingSQL("core/casefile/infrastructure/repository/repository.go", "mystery"))
}

func TestD14OnlyFilesOfAContextAreChecked(t *testing.T) {
	requireNone(t, contextConfig(),
		queryingSQL("core/platform/infrastructure/database/migrate.go", "goose_db_version", "casefiles"),
		queryingSQL("apps/server/internal/queries.go", "iam_users"),
	)
}

func TestD14ATableIsReportedOncePerOccurrence(t *testing.T) {
	file := queryingSQL("core/casefile/infrastructure/repository/repository.go", "iam_users")
	file.SQL = append(file.SQL, file.SQL[0])
	file.SQL[1].Line = 20

	assert.Equal(t, []string{"D14-foreign-table:iam_users", "D14-foreign-table:iam_users"}, check(t, contextConfig(), file))
}

func TestADisabledContextRuleReportsNothing(t *testing.T) {
	config := contextConfig()
	config.Disable = []string{dddcheck.RuleForeignContext}

	requireNone(t, config, importing("core/casefile/application/open/handler.go", "core/iam/domain/aggregates/user"))
}
