package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const openPackage = "core/casefile/application/open"

func reaching(name string, targets ...string) dddcheck.Field {
	field := dddcheck.Field{Name: name, Line: 4}
	for _, target := range targets {
		field.Reaches = append(field.Reaches, dddcheck.TypeRef{Directory: openPackage, Name: target})
	}
	return field
}

func packageDeclaring(types ...dddcheck.Type) dddcheck.File {
	return dddcheck.File{Path: openPackage + "/message.go", Types: types}
}

func TestD10ANestedStructReachedByAMessageIsFollowed(t *testing.T) {
	got := check(t, contextConfig(), packageDeclaring(
		structType("Query", reaching("Filters", "Filters")),
		structType("Filters", rawField("ProjectID")),
	))

	assert.Equal(t, []string{"D10-raw-identity:Filters.ProjectID"}, got)
}

func TestD10TheFindingNamesTheMessageAndSitsOnTheNestedField(t *testing.T) {
	findings := dddcheck.Check(contextConfig(), []dddcheck.File{packageDeclaring(
		structType("Command", reaching("Projects", "ProjectInput")),
		structType("ProjectInput", dddcheck.Field{Name: "ID", Line: 9, RawText: true}),
	)})

	assert.Len(t, findings, 1)
	assert.Equal(t, 9, findings[0].Line)
	assert.Equal(t, openPackage+"/message.go", findings[0].Path)
	assert.Contains(t, findings[0].Message, "Command")
}

func TestD10ANestedStructInAnotherFileOfThePackageIsFollowed(t *testing.T) {
	nested := dddcheck.File{
		Path:  openPackage + "/input.go",
		Types: []dddcheck.Type{structType("ProjectInput", rawField("ID"))},
	}
	message := dddcheck.File{
		Path:  openPackage + "/message.go",
		Types: []dddcheck.Type{structType("Command", reaching("Projects", "ProjectInput"))},
	}

	got := dddcheck.Check(contextConfig(), []dddcheck.File{message, nested})

	assert.Equal(t, []string{"D10-raw-identity:ProjectInput.ID"}, summary(got))
	assert.Equal(t, openPackage+"/input.go", got[0].Path)
}

func TestD10FollowsAtAnyDepth(t *testing.T) {
	got := check(t, contextConfig(), packageDeclaring(
		structType("Query", reaching("A", "A")),
		structType("A", reaching("B", "B")),
		structType("B", reaching("C", "C")),
		structType("C", rawField("OwnerID")),
	))

	assert.Equal(t, []string{"D10-raw-identity:C.OwnerID"}, got)
}

func TestD10ASelfReferringStructDoesNotLoop(t *testing.T) {
	got := check(t, contextConfig(), packageDeclaring(
		structType("Query", reaching("Tree", "Node")),
		structType("Node", reaching("Children", "Node"), reaching("Other", "Other"), rawField("ParentID")),
		structType("Other", reaching("Back", "Node")),
	))

	assert.Equal(t, []string{"D10-raw-identity:Node.ParentID"}, got)
}

func TestD10AStructReachedByTwoMessagesIsReportedOnce(t *testing.T) {
	got := check(t, contextConfig(), packageDeclaring(
		structType("Command", reaching("Filters", "Filters")),
		structType("Query", reaching("Filters", "Filters")),
		structType("Filters", rawField("ProjectID")),
	))

	assert.Equal(t, []string{"D10-raw-identity:Filters.ProjectID"}, got)
}

func TestD10AMessageReachedByAnotherMessageIsReportedOnceAsItself(t *testing.T) {
	got := check(t, contextConfig(), packageDeclaring(
		structType("Command", reaching("Inner", "Query"), rawField("OwnerID")),
		structType("Query", rawField("ProjectID")),
	))

	assert.Equal(t, []string{"D10-raw-identity:Command.OwnerID", "D10-raw-identity:Query.ProjectID"}, got)
}

func TestD10TheMessageNamedInTheFindingIsTheSameWhateverTheOrderOfTheFiles(t *testing.T) {
	command := dddcheck.File{Path: openPackage + "/a.go", Types: []dddcheck.Type{structType("Command", reaching("F", "Filters"))}}
	query := dddcheck.File{Path: openPackage + "/b.go", Types: []dddcheck.Type{structType("Query", reaching("F", "Filters"))}}
	filters := dddcheck.File{Path: openPackage + "/c.go", Types: []dddcheck.Type{structType("Filters", rawField("ProjectID"))}}

	first := dddcheck.Check(contextConfig(), []dddcheck.File{command, query, filters})
	second := dddcheck.Check(contextConfig(), []dddcheck.File{filters, query, command})

	assert.Equal(t, first, second)
}

func TestD10AStructNoMessageReachesKeepsItsText(t *testing.T) {
	requireNone(t, contextConfig(), packageDeclaring(
		structType("Query", rawField("Name")),
		structType("View", rawField("ProjectID")),
		structType("Result", reaching("Views", "View")),
	))
}

func TestD10TypesOfOtherPackagesAreNotFollowed(t *testing.T) {
	field := dddcheck.Field{Name: "Filters", Line: 4, Reaches: []dddcheck.TypeRef{{Directory: "core/casefile/application/other", Name: "Filters"}}}
	other := dddcheck.File{Path: "core/casefile/application/other/filters.go", Types: []dddcheck.Type{structType("Filters", rawField("ProjectID"))}}

	got := check(t, contextConfig(), packageDeclaring(structType("Query", field)), other)

	assert.Empty(t, got)
}

func TestD10ANestedStructOutsideTheApplicationLayerIsNotReported(t *testing.T) {
	domain := "core/casefile/domain/valueobjects/x"
	field := dddcheck.Field{Name: "F", Line: 4, Reaches: []dddcheck.TypeRef{{Directory: domain, Name: "F"}}}
	nested := dddcheck.File{Path: domain + "/f.go", Types: []dddcheck.Type{structType("F", rawField("ProjectID"))}}

	assert.Empty(t, check(t, contextConfig(), packageDeclaring(structType("Query", field)), nested))
}

func TestD10ANestedIdentityIsAllowedBySymbol(t *testing.T) {
	config := contextConfig()
	config.Allow = []dddcheck.Allowance{{Rule: dddcheck.RuleRawIdentity, Path: openPackage, Symbol: "Filters.ProjectID", Reason: "legacy"}}

	requireNone(t, config, packageDeclaring(
		structType("Query", reaching("Filters", "Filters")),
		structType("Filters", rawField("ProjectID")),
	))
}

func TestD10NestedWhatLooksLikeAnIdentityButIsNotIsLeftAlone(t *testing.T) {
	requireNone(t, contextConfig(), packageDeclaring(
		structType("Query", reaching("Filters", "Filters")),
		structType("Filters", rawField("Name"), dddcheck.Field{Name: "ProjectID", Line: 5}),
	))
}
