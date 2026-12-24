package extractor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
	"github.com/gavelcode/gavel-tools/lint/lang/go/dddcheck/extractor"
)

func TestFieldsOfTextAreMarkedAsRawText(t *testing.T) {
	file := extractIn(t, "core/casefile/application/open/command.go", `package open

type Command struct {
	One    string
	Many   []string
	Fixed  [2]string
	Keyed  map[string]int
	Valued map[int]string
	Opt    *string
	Count  int
	Bytes  []int
	Named  Identity
	Typed  uuid.UUID
	Boxed  (string)
}

type Identity string
`)
	declared := typeNamed(t, file, "Command")

	for _, name := range []string{"One", "Many", "Fixed", "Keyed", "Valued", "Opt", "Boxed"} {
		assert.True(t, fieldNamed(t, declared, name).RawText, name)
	}
	for _, name := range []string{"Count", "Bytes", "Named", "Typed"} {
		assert.False(t, fieldNamed(t, declared, name).RawText, name)
	}
}

func TestFieldsHoldingASliceOrAMapAreCollectionsAlsoThroughALocalAlias(t *testing.T) {
	file := extractIn(t, "core/casefile/domain/aggregates/casefile/casefile.go", `package casefile

type Items []Item
type Item struct{}

type Casefile struct {
	items   []Item
	labels  map[string]string
	aliased Items
	boxed   ([]Item)
	fixed   [3]Item
	single  Item
	pointer *Items
	chain   chan Item
}
`)
	declared := typeNamed(t, file, "Casefile")

	for _, name := range []string{"items", "labels", "aliased", "boxed"} {
		assert.True(t, fieldNamed(t, declared, name).Collection, name)
	}
	for _, name := range []string{"fixed", "single", "pointer", "chain"} {
		assert.False(t, fieldNamed(t, declared, name).Collection, name)
	}
}

func TestFieldTypesResolveToTheDirectoryOfTheirPackage(t *testing.T) {
	file := extractIn(t, "core/casefile/domain/services/rules.go", `package services

import (
	"context"

	repo "example.test/app/core/casefile/domain/repositories"
	"example.test/app/core/iam/domain/aggregates/user"
)

type Rules struct {
	casefiles repo.Casefiles
	owner     *user.User
	local     Clock
	std       context.Context
	builtin   int
}

type Clock interface{}
`)
	declared := typeNamed(t, file, "Rules")

	assert.Equal(t, dddcheck.TypeRef{Directory: "core/casefile/domain/repositories", Name: "Casefiles"}, fieldNamed(t, declared, "casefiles").Type)
	assert.Equal(t, dddcheck.TypeRef{Directory: "core/iam/domain/aggregates/user", Name: "User"}, fieldNamed(t, declared, "owner").Type)
	assert.Equal(t, dddcheck.TypeRef{Directory: "core/casefile/domain/services", Name: "Clock"}, fieldNamed(t, declared, "local").Type)
	assert.Equal(t, dddcheck.TypeRef{Directory: "context", Name: "Context"}, fieldNamed(t, declared, "std").Type)
	assert.Equal(t, dddcheck.TypeRef{}, fieldNamed(t, declared, "builtin").Type)
}

func methodsOf(t *testing.T, body string) dddcheck.File {
	t.Helper()
	return extractIn(t, "core/casefile/domain/aggregates/casefile/casefile.go", "package casefile\n\nconst Closed = \"closed\"\n\ntype Casefile struct {\n\tname   string\n\tstatus string\n\titems  []string\n\tfresh  bool\n}\n\n"+body)
}

func TestAMethodRecordsWhatItAssignsToItsReceiver(t *testing.T) {
	file := methodsOf(t, `func (c *Casefile) Rename(name string) {
	c.name = name
}

func (c *Casefile) MarkFresh() {
	c.fresh = true
}

func (c *Casefile) Close() {
	c.status = Closed
}

func (c *Casefile) Both(name string) {
	c.name, c.fresh = name, false
}

func (c *Casefile) Forget() {
	c.items = []string{}
}

func (c *Casefile) Guarded(name string) {
	if name != "" {
		c.name = name
	}
}

func (c *Casefile) Computes(name string) {
	c.name = name + "!"
}

func (c *Casefile) Counts() {
	c.items = append(c.items, "x")
	c.fresh = false
}

func (c *Casefile) Local(name string) {
	other := name
	c.name = other
}

func (c *Casefile) Clear() {
	c.items = nil
}
`)

	rename := methodNamed(t, file, "Rename")
	assert.True(t, rename.Public)
	assert.True(t, rename.ReturnsNothing)
	assert.Zero(t, rename.OtherStatements)
	assert.Equal(t, []dddcheck.Assignment{{Field: "name", Line: 13, From: dddcheck.AssignedFromParameter}}, rename.Assignments)
	assert.Equal(t, []dddcheck.Assignment{{Field: "fresh", Line: 17, From: dddcheck.AssignedFromConstant}}, methodNamed(t, file, "MarkFresh").Assignments)
	assert.Equal(t, []dddcheck.Assignment{{Field: "status", Line: 21, From: dddcheck.AssignedFromConstant}}, methodNamed(t, file, "Close").Assignments)
	assert.Equal(t, []dddcheck.Assignment{
		{Field: "name", Line: 25, From: dddcheck.AssignedFromParameter},
		{Field: "fresh", Line: 25, From: dddcheck.AssignedFromConstant},
	}, methodNamed(t, file, "Both").Assignments)
	assert.Equal(t, []dddcheck.Assignment{{Field: "items", Line: 29, From: dddcheck.AssignedFromOther}}, methodNamed(t, file, "Forget").Assignments)
	guarded := methodNamed(t, file, "Guarded")
	assert.Equal(t, 1, guarded.OtherStatements)
	assert.Empty(t, guarded.Assignments)
	assert.Equal(t, dddcheck.AssignedFromOther, methodNamed(t, file, "Computes").Assignments[0].From)
	counts := methodNamed(t, file, "Counts")
	assert.Zero(t, counts.OtherStatements)
	assert.Len(t, counts.Assignments, 2)
	assert.Equal(t, dddcheck.AssignedFromOther, counts.Assignments[0].From)
	local := methodNamed(t, file, "Local")
	assert.Equal(t, 1, local.OtherStatements)
	assert.Len(t, local.Assignments, 1)
	assert.Equal(t, dddcheck.AssignedFromOther, local.Assignments[0].From)
	assert.Equal(t, dddcheck.AssignedFromOther, methodNamed(t, file, "Clear").Assignments[0].From)
}

func TestAnAssignmentThroughAnIndexAPointerOrAnInnerFieldIsOfTheFieldItStartsFrom(t *testing.T) {
	file := extractIn(t, "core/casefile/domain/aggregates/casefile/casefile.go", `package casefile

type Casefile struct {
	labels map[string]string
	count  *int
	total  int
	inner  Inner
}

type Inner struct{ name string }

func (c *Casefile) Label(key, value string) { c.labels[key] = value }
func (c *Casefile) Count(value int)         { *c.count = value }
func (c *Casefile) Owe()                    { c.total = -1 }
func (c *Casefile) Flip(value int)          { (c.total) = value }
func (c *Casefile) Rename(name string)      { c.inner.name = name }
func (c *Casefile) Negate(value int)        { c.total = -value }
func (c *Casefile) Two()                    { c.total, c.count = both() }
func (c *Casefile) Global(value int)        { shared[0] = value }
func (c *Casefile) Call(value int)          { at().total = value }
func (c *Casefile) Add(value int)           { c.total += value }
`)

	want := map[string]dddcheck.Assignment{
		"Label":  {Field: "labels", Line: 12, From: dddcheck.AssignedFromParameter},
		"Count":  {Field: "count", Line: 13, From: dddcheck.AssignedFromParameter},
		"Owe":    {Field: "total", Line: 14, From: dddcheck.AssignedFromConstant},
		"Flip":   {Field: "total", Line: 15, From: dddcheck.AssignedFromParameter},
		"Rename": {Field: "inner", Line: 16, From: dddcheck.AssignedFromParameter},
		"Negate": {Field: "total", Line: 17, From: dddcheck.AssignedFromOther},
	}
	for name, assignment := range want {
		assert.Equal(t, []dddcheck.Assignment{assignment}, methodNamed(t, file, name).Assignments, name)
	}
	two := methodNamed(t, file, "Two").Assignments
	assert.Len(t, two, 2)
	assert.Equal(t, dddcheck.AssignedFromOther, two[0].From)
	for _, name := range []string{"Global", "Call", "Add"} {
		method := methodNamed(t, file, name)
		assert.Empty(t, method.Assignments, name)
		assert.Equal(t, 1, method.OtherStatements, name)
	}
}

func TestMethodsWithoutABodyRecordNothing(t *testing.T) {
	file := extractIn(t, "core/casefile/domain/services/rules.go", "package services\n\ntype Rules struct{}\n\nfunc (r *Rules) Assembly(name string)\n")

	method := methodNamed(t, file, "Assembly")
	assert.Empty(t, method.Assignments)
	assert.Empty(t, method.ReturnedFields)
	assert.Empty(t, method.Calls)
	assert.Zero(t, method.OtherStatements)
}

func TestMethodsThatCannotMutateTheReceiverRecordNoAssignments(t *testing.T) {
	file := methodsOf(t, `func (c Casefile) ByValue(name string) {
	c.name = name
}

func (c *Casefile) rename(name string) {
	c.name = name
}

func (*Casefile) Anonymous(name string) {
}

func (c *Casefile) Fails(name string) error {
	c.name = name
	return nil
}
`)

	byValue := methodNamed(t, file, "ByValue")
	assert.Empty(t, byValue.Assignments)
	assert.True(t, byValue.ReturnsNothing)
	assert.False(t, methodNamed(t, file, "rename").Public)
	assert.Empty(t, methodNamed(t, file, "Anonymous").Assignments)
	fails := methodNamed(t, file, "Fails")
	assert.False(t, fails.ReturnsNothing)
}

func TestAMethodRecordsTheReceiverFieldsItReturnsAsIs(t *testing.T) {
	file := methodsOf(t, `func (c Casefile) Items() []string {
	return c.items
}

func (c *Casefile) Pair() ([]string, string) {
	return c.items, c.name
}

func (c Casefile) Copy() []string {
	return append([]string(nil), c.items...)
}

func (c Casefile) Nested() func() []string {
	return func() []string { return c.items }
}

func (c Casefile) Name() string {
	return c.name
}

func (c Casefile) Elsewhere(other Casefile) []string {
	return other.items
}
`)

	assert.Equal(t, []string{"items"}, methodNamed(t, file, "Items").ReturnedFields)
	assert.Equal(t, []string{"items", "name"}, methodNamed(t, file, "Pair").ReturnedFields)
	assert.Empty(t, methodNamed(t, file, "Copy").ReturnedFields)
	assert.Empty(t, methodNamed(t, file, "Nested").ReturnedFields)
	assert.Equal(t, []string{"name"}, methodNamed(t, file, "Name").ReturnedFields)
	assert.Empty(t, methodNamed(t, file, "Elsewhere").ReturnedFields)
}

func TestCallsResolveTheTypeOfTheirReceiverFromParametersFieldsAndTheReceiver(t *testing.T) {
	file := extractIn(t, "core/casefile/domain/services/rules.go", `package services

import "example.test/app/core/casefile/domain/repositories"

type Rules struct {
	casefiles repositories.Casefiles
	inner     helper
}

type helper struct {
	store repositories.Evidences
}

func (r Rules) Decide(extra repositories.Others, plain int) {
	r.casefiles.Save(nil)
	extra.Delete(nil)
	r.inner.store.Insert(nil)
	plain.Update()
	unknown.Save()
	r.casefiles.Find()
}

func Free(repo repositories.Casefiles) {
	repo.Store(nil)
}
`)

	assert.Equal(t, []dddcheck.Call{
		{Name: "Save", Line: 15, Receiver: dddcheck.TypeRef{Directory: "core/casefile/domain/repositories", Name: "Casefiles"}},
		{Name: "Delete", Line: 16, Receiver: dddcheck.TypeRef{Directory: "core/casefile/domain/repositories", Name: "Others"}},
		{Name: "Insert", Line: 17, Receiver: dddcheck.TypeRef{Directory: "core/casefile/domain/repositories", Name: "Evidences"}},
		{Name: "Find", Line: 20, Receiver: dddcheck.TypeRef{Directory: "core/casefile/domain/repositories", Name: "Casefiles"}},
	}, methodNamed(t, file, "Decide").Calls)
	assert.Equal(t, []dddcheck.Call{
		{Name: "Store", Line: 24, Receiver: dddcheck.TypeRef{Directory: "core/casefile/domain/repositories", Name: "Casefiles"}},
	}, functionNamed(t, file, "Free").Calls)
}

func TestCallsThroughPointersParenthesesAndMajorVersionsAreResolved(t *testing.T) {
	file := extractIn(t, "core/casefile/domain/services/rules.go", `package services

import (
	_ "example.test/app/core/casefile/domain/effects"
	. "example.test/app/core/casefile/domain/dotted"
	"example.test/app/core/casefile/domain/repositories/v2"
)

func Free(repo *repositories.Casefiles, boxed (repositories.Casefiles)) {
	(*repo).Save(nil)
	(boxed).Delete(nil)
	repo.All()[0].Save(nil)
	plain()
}
`)
	target := dddcheck.TypeRef{Directory: "core/casefile/domain/repositories/v2", Name: "Casefiles"}

	assert.Equal(t, []dddcheck.Call{
		{Name: "Save", Line: 10, Receiver: target},
		{Name: "Delete", Line: 11, Receiver: target},
		{Name: "All", Line: 12, Receiver: target},
	}, functionNamed(t, file, "Free").Calls)
}

func TestFieldsOfATypeDeclaredInAnotherFileOfThePackageAreResolved(t *testing.T) {
	files := extractPackage(t,
		extractor.Source{Path: "core/casefile/domain/services/a.go", Content: []byte("package services\n\nimport \"example.test/app/core/casefile/domain/repositories\"\n\ntype Rules struct{ casefiles repositories.Casefiles }\n")},
		extractor.Source{Path: "core/casefile/domain/services/b.go", Content: []byte("package services\n\nfunc (r Rules) Decide() { r.casefiles.Save(nil) }\n")},
	)

	assert.Len(t, methodNamed(t, files[1], "Decide").Calls, 1)
}
