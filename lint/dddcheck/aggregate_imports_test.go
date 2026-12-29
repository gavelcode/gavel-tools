package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const ruleD18 = "D18-aggregate-uses-aggregate"

func ruleFindings(findings []dddcheck.Finding, ruleID string) []dddcheck.Finding {
	var found []dddcheck.Finding
	for _, candidate := range findings {
		if candidate.Rule == ruleID {
			found = append(found, candidate)
		}
	}
	return found
}

func only(findings []dddcheck.Finding, ruleID string) []string {
	found := []string{}
	for _, candidate := range ruleFindings(findings, ruleID) {
		found = append(found, candidate.Symbol)
	}
	return found
}

func TestD18AnAggregateImportingAnotherAggregateIsReported(t *testing.T) {
	importer := importing(aggregateDirectory+"casefile.go", "core/casefile/domain/aggregates/evidence", "core/iam/domain/aggregates/user")

	got := only(dddcheckFindings(contextConfig(), importer), ruleD18)

	assert.Equal(t, []string{"core/casefile/domain/aggregates/evidence", "core/iam/domain/aggregates/user"}, got)
}

func TestD18AnAggregateAndItsOwnSubPackageAreTheSameAggregate(t *testing.T) {
	inner := importing(aggregateDirectory+"events/events.go", "core/casefile/domain/aggregates/casefile")
	outer := importing(aggregateDirectory+"casefile.go", "core/casefile/domain/aggregates/casefile/events")

	assert.Empty(t, only(dddcheckFindings(contextConfig(), inner, outer), ruleD18))
}

func TestD18AnAggregateWhoseNameStartsLikeAnotherIsAnotherAggregate(t *testing.T) {
	importer := importing(aggregateDirectory+"casefile.go", "core/casefile/domain/aggregates/casefile2")

	assert.Equal(t, []string{"core/casefile/domain/aggregates/casefile2"}, only(dddcheckFindings(contextConfig(), importer), ruleD18))
}

func TestD18WhatIsNotAnAggregateImportingAnAggregateIsLeftAlone(t *testing.T) {
	target := "core/casefile/domain/aggregates/evidence"
	cases := map[string]dddcheck.File{
		"value object":   importing("core/casefile/domain/valueobjects/size/size.go", target),
		"service":        importing("core/casefile/domain/services/rules.go", target),
		"application":    importing("core/casefile/application/open/handler.go", target),
		"infrastructure": importing("core/casefile/infrastructure/repository/repository.go", target),
	}
	for name, file := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, only(dddcheckFindings(contextConfig(), file), ruleD18))
		})
	}
}

func TestD18AnAggregateMayImportWhatIsNotAnAggregate(t *testing.T) {
	importer := importing(aggregateDirectory+"casefile.go",
		"core/casefile/domain/valueobjects/casefileid", "core/platform/domain/clock", "core/casefile/domain/repositories")

	assert.Empty(t, only(dddcheckFindings(contextConfig(), importer), ruleD18))
}

func TestD18TheFindingPointsAtTheImportAndSaysWhatToDo(t *testing.T) {
	importer := importing(aggregateDirectory+"casefile.go", "core/casefile/domain/valueobjects/casefileid", "core/casefile/domain/aggregates/evidence")

	found := ruleFindings(dddcheckFindings(contextConfig(), importer), ruleD18)

	require.Len(t, found, 1)
	assert.Equal(t, 4, found[0].Line)
	assert.Contains(t, found[0].Message, "identity")
}

func TestD18IsOffWithoutTheAggregatesRole(t *testing.T) {
	config := contextConfig()
	delete(config.Roles, dddcheck.RoleAggregates)

	assert.Empty(t, only(dddcheckFindings(config, importing(aggregateDirectory+"casefile.go", "core/casefile/domain/aggregates/evidence")), ruleD18))
}

func TestD18CanBeDisabledAndAllowed(t *testing.T) {
	importer := importing(aggregateDirectory+"casefile.go", "core/casefile/domain/aggregates/evidence")
	disabled := contextConfig()
	disabled.Disable = []string{ruleD18}

	assert.Empty(t, only(dddcheckFindings(disabled, importer), ruleD18))
	assert.Empty(t, only(dddcheckFindings(allowing(ruleD18, "core/casefile/domain/aggregates/casefile", ""), importer), ruleD18))
}
