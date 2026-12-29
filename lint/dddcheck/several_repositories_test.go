package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const (
	ruleD19        = "D19-several-aggregates-in-a-use-case"
	useCasePackage = "core/casefile/application/open/"
)

func onRepository(name string, line int, call string) dddcheck.Call {
	return dddcheck.Call{Name: call, Line: line, Receiver: dddcheck.TypeRef{Directory: repositoriesDirectory, Name: name}}
}

func useCaseFile(fileName string, owner string, calls ...dddcheck.Call) dddcheck.File {
	method := dddcheck.Method{Callable: dddcheck.Callable{Name: "Execute", Line: 9, Calls: calls}, Owner: owner}
	return dddcheck.File{Path: useCasePackage + fileName, Methods: []dddcheck.Method{method}}
}

func TestD19WritingOnASecondRepositoryIsReportedOnThatCall(t *testing.T) {
	file := useCaseFile("handler.go", "Handler", onRepository("Casefiles", 10, "Save"), onRepository("Evidences", 11, "Save"))

	found := ruleFindings(dddcheckFindings(contextConfig(), file), ruleD19)

	require.Len(t, found, 1)
	assert.Equal(t, 11, found[0].Line)
	assert.Equal(t, "Handler.Execute", found[0].Symbol)
	assert.Contains(t, found[0].Message, repositoriesDirectory+".Casefiles")
	assert.Contains(t, found[0].Message, repositoriesDirectory+".Evidences")
}

func TestD19EveryWritingCallOnTheRepositoriesAfterTheFirstIsReported(t *testing.T) {
	file := useCaseFile("handler.go", "Handler",
		onRepository("Casefiles", 10, "Save"),
		onRepository("Evidences", 11, "Add"),
		onRepository("Casefiles", 12, "Delete"),
		onRepository("Rulings", 13, "Update"),
		onRepository("Evidences", 14, "Remove"),
	)

	found := ruleFindings(dddcheckFindings(contextConfig(), file), ruleD19)

	lines := []int{}
	for _, one := range found {
		lines = append(lines, one.Line)
	}
	assert.Equal(t, []int{11, 13, 14}, lines)
}

func TestD19TheFirstRepositoryIsTheOneOfTheFirstWriteInTheOrderOfFilesAndLines(t *testing.T) {
	later := useCaseFile("b_handler.go", "Second", onRepository("Casefiles", 4, "Save"))
	earlier := useCaseFile("a_handler.go", "First", onRepository("Evidences", 20, "Save"))

	found := ruleFindings(dddcheckFindings(contextConfig(), later, earlier), ruleD19)

	require.Len(t, found, 1)
	assert.Equal(t, useCasePackage+"b_handler.go", found[0].Path)
	assert.Equal(t, "Second.Execute", found[0].Symbol)
}

func TestD19AFreeFunctionIsCheckedToo(t *testing.T) {
	function := dddcheck.Function{Callable: dddcheck.Callable{Name: "run", Line: 9, Calls: []dddcheck.Call{
		onRepository("Casefiles", 10, "Save"), onRepository("Evidences", 11, "Save"),
	}}}
	file := dddcheck.File{Path: useCasePackage + "run.go", Functions: []dddcheck.Function{function}}

	assert.Equal(t, []string{"run"}, only(dddcheckFindings(contextConfig(), file), ruleD19))
}

func TestD19AWritingNameIsAWordOfTheListAloneOrFollowedByACapital(t *testing.T) {
	for call, reported := range map[string]bool{
		"Save": true, "Delete": true, "Remove": true, "Update": true, "Store": true, "Insert": true, "Add": true,
		"DeleteAllForUser": true, "AddMany": true, "SaveAll": true,
		"Saved": false, "Address": false, "Adder": false, "Find": false, "Exists": false, "Updates": false, "save": false, "Save2": false,
	} {
		t.Run(call, func(t *testing.T) {
			file := useCaseFile("handler.go", "Handler", onRepository("Casefiles", 10, "Save"), onRepository("Evidences", 11, call))

			assert.Equal(t, reported, len(only(dddcheckFindings(contextConfig(), file), ruleD19)) == 1)
		})
	}
}

func TestD19ReadingFromASecondRepositoryIsFine(t *testing.T) {
	file := useCaseFile("handler.go", "Handler", onRepository("Casefiles", 10, "Save"), onRepository("Evidences", 11, "Find"), onRepository("Evidences", 12, "ByID"))

	assert.Empty(t, only(dddcheckFindings(contextConfig(), file), ruleD19))
}

func TestD19WritingSeveralTimesOnTheSameRepositoryIsFine(t *testing.T) {
	file := useCaseFile("handler.go", "Handler", onRepository("Casefiles", 10, "Save"), onRepository("Casefiles", 11, "Save"), onRepository("Casefiles", 12, "Delete"))

	assert.Empty(t, only(dddcheckFindings(contextConfig(), file), ruleD19))
}

func TestD19TheSameNameInAnotherDirectoryIsAnotherRepository(t *testing.T) {
	other := dddcheck.Call{Name: "Save", Line: 11, Receiver: dddcheck.TypeRef{Directory: "core/iam/domain/repositories", Name: "Casefiles"}}
	file := useCaseFile("handler.go", "Handler", onRepository("Casefiles", 10, "Save"), other)

	assert.Equal(t, []string{"Handler.Execute"}, only(dddcheckFindings(contextConfig(), file), ruleD19))
}

func TestD19EachPackageHasItsOwnFirstRepository(t *testing.T) {
	first := dddcheck.File{Path: useCasePackage + "handler.go", Methods: []dddcheck.Method{
		{Callable: dddcheck.Callable{Name: "Execute", Line: 9, Calls: []dddcheck.Call{onRepository("Casefiles", 10, "Save")}}, Owner: "Handler"},
	}}
	second := dddcheck.File{Path: "core/casefile/application/close/handler.go", Methods: []dddcheck.Method{
		{Callable: dddcheck.Callable{Name: "Execute", Line: 9, Calls: []dddcheck.Call{onRepository("Evidences", 10, "Save")}}, Owner: "Handler"},
	}}

	assert.Empty(t, only(dddcheckFindings(contextConfig(), first, second), ruleD19))
}

func TestD19OnlyRepositoriesCountAndOnlyTheApplicationIsChecked(t *testing.T) {
	aggregate := dddcheck.Call{Name: "Save", Line: 11, Receiver: dddcheck.TypeRef{Directory: "core/casefile/domain/aggregates/casefile", Name: "Casefile"}}
	unresolved := dddcheck.Call{Name: "Save", Line: 12}
	inApplication := useCaseFile("handler.go", "Handler", onRepository("Casefiles", 10, "Save"), aggregate, unresolved)
	inInfrastructure := dddcheck.File{Path: "core/casefile/infrastructure/store/store.go", Methods: []dddcheck.Method{
		{Callable: dddcheck.Callable{Name: "Run", Line: 9, Calls: []dddcheck.Call{onRepository("Casefiles", 10, "Save"), onRepository("Evidences", 11, "Save")}}, Owner: "Store"},
	}}

	assert.Empty(t, only(dddcheckFindings(contextConfig(), inApplication, inInfrastructure), ruleD19))
}

func TestD19IsOffWithoutTheApplicationLayerAndCanBeDisabledOrAllowed(t *testing.T) {
	file := useCaseFile("handler.go", "Handler", onRepository("Casefiles", 10, "Save"), onRepository("Evidences", 11, "Save"))
	withoutLayer := contextConfig()
	withoutLayer.Application = nil
	disabled := contextConfig()
	disabled.Disable = []string{ruleD19}

	assert.Empty(t, only(dddcheckFindings(withoutLayer, file), ruleD19))
	assert.Empty(t, only(dddcheckFindings(disabled, file), ruleD19))
	assert.Empty(t, only(dddcheckFindings(allowing(ruleD19, "core/casefile/application/open", "Handler.Execute"), file), ruleD19))
}

func TestD16TheWritingNamesAreTheSameAsD19(t *testing.T) {
	for call, reported := range map[string]bool{"Add": true, "DeleteAllForUser": true, "SaveAll": true, "Saved": false, "Address": false} {
		t.Run(call, func(t *testing.T) {
			found := only(dddcheckFindings(contextConfig(), serviceWith(callingOn(repositoriesDirectory, "Casefiles", 14, call))), "D16-service-persists")

			assert.Equal(t, reported, len(found) == 1)
		})
	}
}
