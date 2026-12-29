package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const ruleD20 = "D20-query-writes"

func queryHandler(calls ...dddcheck.Call) dddcheck.File {
	method := dddcheck.Method{Callable: dddcheck.Callable{Name: "Execute", Line: 9, Calls: calls}, Owner: "Handler"}
	return dddcheck.File{Path: queryPackage + "handler.go", Methods: []dddcheck.Method{method}}
}

func callOn(directory, name, call string, line int) dddcheck.Call {
	return dddcheck.Call{Name: call, Line: line, Receiver: dddcheck.TypeRef{Directory: directory, Name: name}}
}

func gatewayFile() dddcheck.File {
	return dddcheck.File{Path: queryPackage + "gateway.go", Types: []dddcheck.Type{
		{Name: "Store", Kind: dddcheck.KindInterface, Line: 3},
		{Name: "Totals", Kind: dddcheck.KindStruct, Line: 5},
	}}
}

func TestD20AQueryCallingAWritingNameOnSomethingThatKeepsThingsIsReported(t *testing.T) {
	cases := map[string]dddcheck.Call{
		"repository": callOn(repositoriesDirectory, "Casefiles", "Save", 12),
		"aggregate":  callOn("core/casefile/domain/aggregates/casefile", "Casefile", "Update", 12),
		"gateway":    callOn("core/casefile/application/list", "Store", "Insert", 12),
		"capital":    callOn(repositoriesDirectory, "Casefiles", "DeleteAllForUser", 12),
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			found := ruleFindings(dddcheckFindings(contextConfig(), queryDeclaring("Query"), gatewayFile(), queryHandler(call)), ruleD20)

			require.Len(t, found, 1)
			assert.Equal(t, 12, found[0].Line)
			assert.Equal(t, "Handler.Execute", found[0].Symbol)
			assert.Contains(t, found[0].Message, call.Name)
		})
	}
}

func TestD20RightCodeInAQueryStaysSilent(t *testing.T) {
	cases := map[string]dddcheck.Call{
		"value object":          callOn("core/casefile/domain/valueobjects/size", "Size", "Add", 12),
		"domain service":        callOn("core/casefile/domain/services", "Rules", "Store", 12),
		"struct of the package": callOn("core/casefile/application/list", "Totals", "Add", 12),
		"other application":     callOn("core/casefile/application/open", "Handler", "Insert", 12),
		"wait group":            callOn("sync", "WaitGroup", "Add", 12),
		"undeclared in package": callOn("core/casefile/application/list", "Unknown", "Add", 12),
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, only(dddcheckFindings(contextConfig(), queryDeclaring("Query"), gatewayFile(), queryHandler(call)), ruleD20))
		})
	}
}

func TestD20EveryWritingCallIsReported(t *testing.T) {
	handler := queryHandler(callOn(repositoriesDirectory, "Casefiles", "Save", 12), callOn(repositoriesDirectory, "Casefiles", "Find", 13), callOn(repositoriesDirectory, "Evidences", "Add", 14))

	found := ruleFindings(dddcheckFindings(contextConfig(), queryDeclaring("Query"), handler), ruleD20)

	require.Len(t, found, 2)
	assert.Equal(t, []int{12, 14}, []int{found[0].Line, found[1].Line})
}

func TestD20AFreeFunctionOfTheQueryIsCheckedToo(t *testing.T) {
	function := dddcheck.Function{Callable: dddcheck.Callable{Name: "load", Line: 9, Calls: []dddcheck.Call{callOn(repositoriesDirectory, "Casefiles", "Save", 12)}}}
	file := dddcheck.File{Path: queryPackage + "load.go", Functions: []dddcheck.Function{function}}

	assert.Equal(t, []string{"load"}, only(dddcheckFindings(contextConfig(), queryDeclaring("Query"), file), ruleD20))
}

func TestD20APackageThatAlsoDeclaresACommandIsNotAQuery(t *testing.T) {
	handler := queryHandler(callOn(repositoriesDirectory, "Casefiles", "Save", 12))

	assert.Empty(t, only(dddcheckFindings(contextConfig(), queryDeclaring("Query", "Command"), handler), ruleD20))
}

func TestD20APackageWithoutAQueryIsNotChecked(t *testing.T) {
	handler := queryHandler(callOn(repositoriesDirectory, "Casefiles", "Save", 12))

	assert.Empty(t, only(dddcheckFindings(contextConfig(), queryDeclaring("Result"), handler), ruleD20))
}

func TestD20WhatIsNotAWriteOnTheDomainOrTheApplicationIsLeftAlone(t *testing.T) {
	cases := map[string]dddcheck.Call{
		"reading":    callOn(repositoriesDirectory, "Casefiles", "Find", 12),
		"look-alike": callOn(repositoriesDirectory, "Casefiles", "Saved", 12),
		"platform":   callOn("core/platform/cache", "Cache", "Store", 12),
		"unresolved": {Name: "Save", Line: 12},
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, only(dddcheckFindings(contextConfig(), queryDeclaring("Query"), queryHandler(call)), ruleD20))
		})
	}
}

func TestD20IsOffWithoutTheApplicationLayerAndCanBeDisabledOrAllowed(t *testing.T) {
	handler := queryHandler(callOn(repositoriesDirectory, "Casefiles", "Save", 12))
	withoutLayer := contextConfig()
	withoutLayer.Application = nil
	disabled := contextConfig()
	disabled.Disable = []string{ruleD20}

	assert.Empty(t, only(dddcheckFindings(withoutLayer, queryDeclaring("Query"), handler), ruleD20))
	assert.Empty(t, only(dddcheckFindings(disabled, queryDeclaring("Query"), handler), ruleD20))
	assert.Empty(t, only(dddcheckFindings(allowing(ruleD20, "core/casefile/application/list", ""), queryDeclaring("Query"), handler), ruleD20))
}
