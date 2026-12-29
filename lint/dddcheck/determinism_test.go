package dddcheck_test

import (
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
	"github.com/gavelcode/gavel-tools/lint/sarif"
)

func busyTree() []dddcheck.File {
	files := []dddcheck.File{
		messageFile("Command", rawField("ProjectID"), rawField("OwnerIds")),
		queryDeclaring("Query"),
		{Path: openPackage + "/b_query.go", Types: []dddcheck.Type{structType("Query", reaching("Filters", "Filters"))}},
		{Path: openPackage + "/a_filters.go", Types: []dddcheck.Type{structType("Filters", rawField("ProjectID"), reaching("Inner", "Inner"))}},
		{Path: openPackage + "/c_inner.go", Types: []dddcheck.Type{structType("Inner", rawField("OwnerIds"))}},
		importing(queryPackage+"handler.go", "core/casefile/domain/aggregates/casefile", "core/casefile/domain/repositories"),
		importing("core/casefile/application/open/handler.go", "core/iam/domain/aggregates/user", "core/iam/domain/aggregates/role"),
		importing("core/platform/http/router.go", "core/iam/application/getuser", "core/casefile/application/open"),
		queryingSQL("core/casefile/infrastructure/repository/repository.go", "iam_users", "mystery", "audit.events"),
		queryingSQL("core/casefile/infrastructure/repository/other.go", "iam_users", "mystery"),
		aggregateWith(setter("MarkFresh", dddcheck.AssignedFromConstant), returning("Items", "items"), returning("Labels", "labels")),
		importing("core/casefile/domain/aggregates/zeta/zeta.go", "core/casefile/domain/aggregates/alpha", "core/iam/domain/aggregates/user"),
		useCaseFile("b_handler.go", "Second", onRepository("Casefiles", 4, "Save"), onRepository("Rulings", 6, "Add")),
		useCaseFile("a_handler.go", "First", onRepository("Evidences", 20, "Save")),
		queryHandler(callOn(repositoriesDirectory, "Casefiles", "Save", 12), callOn("core/casefile/domain/aggregates/casefile", "Casefile", "Add", 13)),
		apiFile("b_handler.go", []dddcheck.Method{endpoint("Handler", "Create", 20, plain("both", 21))}),
		apiFile("a_helpers.go", nil, helper("both", 5, running(openUseCase, "Handler", 6), running(listUseCase, "Handler", 7)),
			helper("ping", 10, plain("pong", 11), running(openUseCase, "Opener", 12)),
			helper("pong", 20, plain("ping", 21), running(listUseCase, "Lister", 22))),
		decidingFile("core/casefile/infrastructure/repository/zeta.go", 9, "state = 'open'"),
		decidingFile("core/casefile/infrastructure/repository/alpha.go", 9, "CASE ... END"),
		publicFieldFile("core/casefile/domain/aggregates/legacy/plate.go"),
		publicFieldFile("core/iam/domain/aggregates/legacy/plate.go"),
		serviceWith(callingOn(repositoriesDirectory, "Casefiles", 14, "Save", "Delete")),
		userPackageFile([]dddcheck.Function{
			producing("ReconstituteUser", 40, parametersNamed("id", "email"), []dddcheck.FieldSet{setting("id", "id"), setting("email", "email")}, nil),
			producing("NewUser", 20, parametersNamed("id", "email"), []dddcheck.FieldSet{setting("id", "id"), setting("email", "email")},
				[]dddcheck.Failure{failingOn(22, "id", "email")}),
		}),
	}
	for index := range 12 {
		files = append(files, importing("core/casefile/application/many"+string(rune('a'+index))+"/handler.go", "core/iam/domain/aggregates/user"))
	}
	return files
}

func rendered(config dddcheck.Config, files []dddcheck.File) []byte {
	return dddcheck.RenderSARIF(dddcheck.Check(config, files), sarif.Successful())
}

func TestTheReportIsByteIdenticalWhateverTheOrderOfTheFiles(t *testing.T) {
	files := busyTree()
	expected := rendered(interfaceConfig(), files)
	require.Contains(t, string(expected), "D14-foreign-table")
	require.Contains(t, string(expected), "Inner.OwnerIds")
	require.Contains(t, string(expected), "D18-aggregate-uses-aggregate")
	require.Contains(t, string(expected), "D19-several-aggregates-in-a-use-case")
	require.Contains(t, string(expected), "D20-query-writes")
	require.Contains(t, string(expected), "D21-interface-runs-several-use-cases")
	require.Contains(t, string(expected), "D22-sql-decides")
	require.Contains(t, string(expected), "D23-loading-checks-less")

	for seed := range int64(25) {
		shuffled := append([]dddcheck.File(nil), files...)
		rand.New(rand.NewSource(seed)).Shuffle(len(shuffled), func(left, right int) { shuffled[left], shuffled[right] = shuffled[right], shuffled[left] })

		assert.Equal(t, string(expected), string(rendered(interfaceConfig(), shuffled)), "seed %d", seed)
	}
}

func TestTheReportDoesNotDependOnTheOrderOfTheContexts(t *testing.T) {
	files := busyTree()
	expected := rendered(interfaceConfig(), files)
	reversed := interfaceConfig()
	reversed.Contexts = []dddcheck.Context{reversed.Contexts[1], reversed.Contexts[0]}

	assert.Equal(t, string(expected), string(rendered(reversed, files)))
}
