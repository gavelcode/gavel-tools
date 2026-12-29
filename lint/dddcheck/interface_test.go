package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const (
	ruleD21     = "D21-interface-runs-several-use-cases"
	openUseCase = "core/casefile/application/open"
	listUseCase = "core/casefile/application/list"
	apiPackage  = "core/casefile/userinterface/api"
)

func interfaceConfig() dddcheck.Config {
	config := contextConfig()
	config.UserInterface = []string{"core/**/userinterface/..."}
	return config.WithDefaults()
}

func running(directory, typeName string, line int) dddcheck.Call {
	return callOn(directory, typeName, "Execute", line)
}

func plain(name string, line int) dddcheck.Call {
	return dddcheck.Call{Name: name, Line: line, Plain: true}
}

func inClosure(name string, call dddcheck.Call) dddcheck.Call {
	call.Closure = name
	return call
}

func ownMethod(owner, name string, line int) dddcheck.Call {
	return callOn(apiPackage, owner, name, line)
}

func endpoint(owner, name string, line int, calls ...dddcheck.Call) dddcheck.Method {
	return dddcheck.Method{Callable: dddcheck.Callable{Name: name, Line: line, Calls: calls}, Owner: owner}
}

func helper(name string, line int, calls ...dddcheck.Call) dddcheck.Function {
	return dddcheck.Function{Callable: dddcheck.Callable{Name: name, Line: line, Calls: calls}}
}

func apiFile(fileName string, methods []dddcheck.Method, functions ...dddcheck.Function) dddcheck.File {
	return dddcheck.File{Path: apiPackage + "/" + fileName, Methods: methods, Functions: functions}
}

func interfaceFindings(config dddcheck.Config, files ...dddcheck.File) []dddcheck.Finding {
	return ruleFindings(dddcheckFindings(config, files...), ruleD21)
}

func TestD21AFunctionThatRunsTwoUseCasesIsReportedOnItNamingBoth(t *testing.T) {
	file := apiFile("handler.go", []dddcheck.Method{
		endpoint("Handler", "Create", 20, running(openUseCase, "Handler", 21), running(listUseCase, "Handler", 22)),
	})

	found := interfaceFindings(interfaceConfig(), file)

	require.Len(t, found, 1)
	assert.Equal(t, apiPackage+"/handler.go", found[0].Path)
	assert.Equal(t, 20, found[0].Line)
	assert.Equal(t, "Handler.Create", found[0].Symbol)
	assert.Contains(t, found[0].Message, "open.Handler")
	assert.Contains(t, found[0].Message, "list.Handler")
}

func TestD21TheSameUseCaseTwiceIsOne(t *testing.T) {
	file := apiFile("handler.go", []dddcheck.Method{
		endpoint("Handler", "List", 20, running(listUseCase, "Handler", 21), running(listUseCase, "Handler", 25)),
	})

	assert.Empty(t, interfaceFindings(interfaceConfig(), file))
}

func TestD21TwoReceiversOfDifferentTypeAreTwoUseCases(t *testing.T) {
	file := apiFile("handler.go", []dddcheck.Method{
		endpoint("Handler", "Create", 20, running(openUseCase, "Opener", 21), running(openUseCase, "Closer", 22)),
	})

	assert.Equal(t, []string{"Handler.Create"}, only(interfaceFindings(interfaceConfig(), file), ruleD21))
}

func TestD21TheEntryMethodsAreExecuteAndHandleUnlessDeclared(t *testing.T) {
	handle := callOn(openUseCase, "Handler", "Handle", 21)
	run := callOn(listUseCase, "Handler", "Run", 22)
	file := apiFile("handler.go", []dddcheck.Method{endpoint("Handler", "Create", 20, handle, run, running(listUseCase, "Handler", 23))})
	declared := interfaceConfig()
	declared.EntryMethods = []string{"Run"}

	assert.Len(t, interfaceFindings(interfaceConfig(), file), 1)
	assert.Empty(t, interfaceFindings(declared, apiFile("handler.go", []dddcheck.Method{endpoint("Handler", "Create", 20, handle, running(listUseCase, "Handler", 23))})))
	assert.Empty(t, interfaceFindings(declared, file))
}

func TestD21TheJoinIsReportedOnTheLowestFunctionOnly(t *testing.T) {
	file := apiFile("handler.go",
		[]dddcheck.Method{endpoint("Handler", "Create", 10, plain("both", 11))},
		helper("both", 30, running(openUseCase, "Handler", 31), running(listUseCase, "Handler", 32)),
	)

	found := interfaceFindings(interfaceConfig(), file)

	require.Len(t, found, 1)
	assert.Equal(t, "both", found[0].Symbol)
	assert.Equal(t, 30, found[0].Line)
}

func TestD21ACallerThatJoinsWhatItsCalleesRunSeparatelyIsReported(t *testing.T) {
	file := apiFile("handler.go",
		[]dddcheck.Method{endpoint("Handler", "Create", 10, plain("opening", 11), ownMethod("Handler", "closing", 12))},
		helper("opening", 30, running(openUseCase, "Handler", 31)),
	)
	file.Methods = append(file.Methods, endpoint("Handler", "closing", 40, running(listUseCase, "Handler", 41)))

	assert.Equal(t, []string{"Handler.Create"}, only(interfaceFindings(interfaceConfig(), file), ruleD21))
}

func TestD21AFunctionThatRunsOneUseCaseThroughManyHelpersIsFine(t *testing.T) {
	file := apiFile("handler.go",
		[]dddcheck.Method{endpoint("Handler", "Create", 10, plain("first", 11), plain("second", 12))},
		helper("first", 30, running(openUseCase, "Handler", 31)),
		helper("second", 40, running(openUseCase, "Handler", 41)),
	)

	assert.Empty(t, interfaceFindings(interfaceConfig(), file))
}

func TestD21CallsAreFollowedAcrossTheFilesOfThePackage(t *testing.T) {
	entry := apiFile("a_handler.go", []dddcheck.Method{endpoint("Handler", "Create", 10, plain("both", 11))})
	joined := apiFile("b_helpers.go", nil, helper("both", 5, running(openUseCase, "Handler", 6), running(listUseCase, "Handler", 7)))

	found := interfaceFindings(interfaceConfig(), entry, joined)

	require.Len(t, found, 1)
	assert.Equal(t, apiPackage+"/b_helpers.go", found[0].Path)
}

func TestD21ARecursionIsReportedOnceAndEnds(t *testing.T) {
	file := apiFile("handler.go", nil,
		helper("ping", 10, plain("pong", 11), running(openUseCase, "Handler", 12)),
		helper("pong", 20, plain("ping", 21), running(listUseCase, "Handler", 22)),
	)

	found := interfaceFindings(interfaceConfig(), file)

	require.Len(t, found, 1)
	assert.Equal(t, "ping", found[0].Symbol)
}

func TestD21AClosureIsAFunctionOfItsOwn(t *testing.T) {
	enclosing := helper("Command", 10,
		inClosure("func1", running(openUseCase, "Handler", 12)),
		inClosure("func2", running(listUseCase, "Handler", 15)),
	)
	enclosing.Closures = []dddcheck.Closure{{Name: "func1", Line: 11}, {Name: "func2", Line: 14}}

	assert.Empty(t, interfaceFindings(interfaceConfig(), apiFile("command.go", nil, enclosing)))
}

func TestD21AClosureThatRunsTwoUseCasesIsReportedOnTheClosure(t *testing.T) {
	enclosing := helper("Command", 10,
		inClosure("func1", running(openUseCase, "Handler", 12)),
		inClosure("func1", running(listUseCase, "Handler", 13)),
	)
	enclosing.Closures = []dddcheck.Closure{{Name: "func1", Line: 11}}

	found := interfaceFindings(interfaceConfig(), apiFile("command.go", nil, enclosing))

	require.Len(t, found, 1)
	assert.Equal(t, "Command.func1", found[0].Symbol)
	assert.Equal(t, 11, found[0].Line)
}

func TestD21AClosureReachesTheFunctionsOfThePackage(t *testing.T) {
	enclosing := helper("Command", 10, inClosure("func1", plain("both", 12)))
	enclosing.Closures = []dddcheck.Closure{{Name: "func1", Line: 11}}
	file := apiFile("command.go", nil, enclosing, helper("both", 30, running(openUseCase, "Handler", 31), running(listUseCase, "Handler", 32)))

	assert.Equal(t, []string{"both"}, only(interfaceFindings(interfaceConfig(), file), ruleD21))
}

func TestD21WhatCannotBeResolvedIsNotReported(t *testing.T) {
	unresolved := dddcheck.Call{Name: "Execute", Line: 22}
	outside := callOn("core/platform/jobs", "Runner", "Execute", 23)
	unknown := plain("undeclared", 24)
	file := apiFile("handler.go", []dddcheck.Method{endpoint("Handler", "Create", 20, running(openUseCase, "Handler", 21), unresolved, outside, unknown)})

	assert.Empty(t, interfaceFindings(interfaceConfig(), file))
}

func TestD21OnlyThePackagesOfTheUserInterfaceAreChecked(t *testing.T) {
	calls := []dddcheck.Call{running(openUseCase, "Handler", 21), running(listUseCase, "Handler", 22)}
	elsewhere := dddcheck.File{Path: "core/casefile/infrastructure/jobs/jobs.go", Methods: []dddcheck.Method{endpoint("Jobs", "Run", 20, calls...)}}
	inside := apiFile("handler.go", []dddcheck.Method{endpoint("Handler", "Create", 20, calls...)})

	assert.Empty(t, interfaceFindings(interfaceConfig(), elsewhere))
	assert.Empty(t, interfaceFindings(contextConfig(), inside))
}

func TestD21CanBeDisabledOrAllowed(t *testing.T) {
	file := apiFile("handler.go", []dddcheck.Method{endpoint("Handler", "Create", 20, running(openUseCase, "Handler", 21), running(listUseCase, "Handler", 22))})
	disabled := interfaceConfig()
	disabled.Disable = []string{ruleD21}
	allowed := interfaceConfig()
	allowed.Allow = []dddcheck.Allowance{{Rule: ruleD21, Path: apiPackage, Symbol: "Handler.Create", Reason: "because"}}

	assert.Empty(t, interfaceFindings(disabled, file))
	assert.Empty(t, interfaceFindings(allowed, file))
}

func TestD21AFunctionDeclaredTwiceIsReadOnce(t *testing.T) {
	first := apiFile("a_handler.go", nil, helper("both", 5, running(openUseCase, "Handler", 6), running(listUseCase, "Handler", 7)))
	second := apiFile("b_handler.go", nil, helper("both", 9, running(openUseCase, "Handler", 10)))

	found := interfaceFindings(interfaceConfig(), first, second)

	require.Len(t, found, 1)
	assert.Equal(t, apiPackage+"/a_handler.go", found[0].Path)
}

func TestD21ACallOnAClosureThatWasNotDeclaredIsIgnored(t *testing.T) {
	enclosing := helper("Command", 10, inClosure("func9", running(openUseCase, "Handler", 12)), running(listUseCase, "Handler", 13))

	assert.Empty(t, interfaceFindings(interfaceConfig(), apiFile("command.go", nil, enclosing)))
}
