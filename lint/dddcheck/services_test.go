package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const repositoriesDirectory = "core/casefile/domain/repositories"

func callingOn(directory, name string, line int, calls ...string) dddcheck.Method {
	method := dddcheck.Method{Callable: dddcheck.Callable{Name: "Decide", Line: 10}, Owner: "Rules"}
	for _, call := range calls {
		method.Calls = append(method.Calls, dddcheck.Call{Name: call, Line: line, Receiver: dddcheck.TypeRef{Directory: directory, Name: name}})
	}
	return method
}

func serviceWith(method dddcheck.Method) dddcheck.File {
	return dddcheck.File{Path: "core/casefile/domain/services/rules.go", Methods: []dddcheck.Method{method}}
}

func TestD16AServiceCallingAPersistenceMethodOfARepositoryIsReported(t *testing.T) {
	for _, call := range []string{"Save", "Delete", "Remove", "Update", "Store", "Insert"} {
		t.Run(call, func(t *testing.T) {
			got := check(t, contextConfig(), serviceWith(callingOn(repositoriesDirectory, "Casefiles", 14, call)))

			assert.Equal(t, []string{"D16-service-persists:Rules.Decide"}, got)
		})
	}
}

func TestD16AFreeFunctionOfAServiceIsCheckedToo(t *testing.T) {
	function := dddcheck.Function{Callable: callingOn(repositoriesDirectory, "Casefiles", 14, "Save").Callable}
	function.Name = "Decide"
	file := dddcheck.File{Path: "core/casefile/domain/services/rules.go", Functions: []dddcheck.Function{function}}

	assert.Equal(t, []string{"D16-service-persists:Decide"}, check(t, contextConfig(), file))
}

func TestD16ReadingFromARepositoryIsFine(t *testing.T) {
	requireNone(t, contextConfig(), serviceWith(callingOn(repositoriesDirectory, "Casefiles", 14, "Find", "ByID", "Exists", "Saved")))
}

func TestD16PersistenceMethodsOnOtherTypesAreFine(t *testing.T) {
	requireNone(t, contextConfig(),
		serviceWith(callingOn("core/casefile/domain/aggregates/casefile", "Casefile", 14, "Save")),
		serviceWith(callingOn("", "", 14, "Save")),
		serviceWith(callingOn("core/platform/cache", "Cache", 14, "Store")),
	)
}

func TestD16AggregatesAndApplicationsMaySaveThroughARepository(t *testing.T) {
	aggregate := dddcheck.File{
		Path:    "core/casefile/domain/aggregates/casefile/casefile.go",
		Methods: []dddcheck.Method{callingOn(repositoriesDirectory, "Casefiles", 14, "Save")},
	}
	application := dddcheck.File{
		Path:    "core/casefile/application/open/handler.go",
		Methods: []dddcheck.Method{callingOn(repositoriesDirectory, "Casefiles", 14, "Save")},
	}

	requireNone(t, contextConfig(), aggregate, application)
}

func TestD16TheFindingPointsAtTheCall(t *testing.T) {
	found := dddcheckFindings(contextConfig(), serviceWith(callingOn(repositoriesDirectory, "Casefiles", 14, "Save")))

	assert.Equal(t, 14, found[0].Line)
	assert.Contains(t, found[0].Message, "Save")
}
