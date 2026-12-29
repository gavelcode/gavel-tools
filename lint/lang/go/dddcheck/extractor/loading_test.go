package extractor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const loadingHead = `package model

import (
	"fmt"
	"time"
)

type User struct {
	id      string
	email   string
	created time.Time
}

type Role string

`

func extractLoading(t *testing.T, source string) dddcheck.File {
	t.Helper()
	return extractOne(t, loadingHead+source)
}

func dependsOn(parameters ...string) dddcheck.Dependence {
	return dddcheck.Dependence{Parameters: parameters}
}

func failureDependencies(callable dddcheck.Callable) []dddcheck.Dependence {
	var found []dddcheck.Dependence
	for _, failure := range callable.Failures {
		found = append(found, failure.DependsOn)
	}
	return found
}

func TestAFunctionYieldsTheLocalTypeOfItsFirstResult(t *testing.T) {
	file := extractLoading(t, `func NewUser() (User, error) { return User{}, nil }
func Pointer() (*User, error) { return nil, nil }
func Many() ([]User, error) { return nil, nil }
func Other() (Role, error) { return "", nil }
func Foreign() (time.Time, error) { return time.Time{}, nil }
func Nothing() error { return nil }
func Plain() User { return User{} }
`)

	assert.Equal(t, "User", functionNamed(t, file, "NewUser").Yields)
	assert.Equal(t, "User", functionNamed(t, file, "Pointer").Yields)
	assert.Empty(t, functionNamed(t, file, "Many").Yields)
	assert.Equal(t, "Role", functionNamed(t, file, "Other").Yields)
	assert.Empty(t, functionNamed(t, file, "Foreign").Yields)
	assert.Empty(t, functionNamed(t, file, "Nothing").Yields)
	assert.Equal(t, "User", functionNamed(t, file, "Plain").Yields)
}

func TestAFunctionSaysWhetherItsLastResultIsAnError(t *testing.T) {
	file := extractLoading(t, `func WithError() (User, error) { return User{}, nil }
func WithoutError() User { return User{} }
`)

	assert.True(t, functionNamed(t, file, "WithError").ReturnsError)
	assert.False(t, functionNamed(t, file, "WithoutError").ReturnsError)
}

func TestTheFieldsAFunctionSetsAreRecordedWithTheParametersTheyComeFrom(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string, at time.Time) User {
	return User{id: id, email: email + "x", created: at.UTC()}
}
`)

	assert.Equal(t, []dddcheck.FieldSet{
		{Field: "created", From: []string{"at"}},
		{Field: "email", From: []string{"email"}},
		{Field: "id", From: []string{"id"}},
	}, functionNamed(t, file, "NewUser").Sets)
}

func TestAFieldSetFromAConstantOrAnotherPackageHasNoParameter(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) User {
	return User{id: id, email: "none", created: time.Now()}
}
`)

	assert.Equal(t, []dddcheck.FieldSet{{Field: "id", From: []string{"id"}}}, functionNamed(t, file, "NewUser").Sets)
}

func TestFieldsSetThroughAVariableAndAnAssignmentAreRecorded(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string) User {
	created := User{id: id}
	created.email = email
	return created
}
`)

	assert.Equal(t, []dddcheck.FieldSet{
		{Field: "email", From: []string{"email"}},
		{Field: "id", From: []string{"id"}},
	}, functionNamed(t, file, "NewUser").Sets)
}

func TestValuesWorkedOutFromAParameterKeepTheParameterAsTheirOrigin(t *testing.T) {
	file := extractLoading(t, `func NewUser(secret string, parts []string) (User, error) {
	hash := fmt.Sprint(secret)
	copied := make([]string, len(parts))
	copy(copied, parts)
	var last string
	for _, part := range parts {
		last = part
	}
	return User{id: hash, email: last + copied[0]}, nil
}
`)

	assert.Equal(t, []dddcheck.FieldSet{
		{Field: "email", From: []string{"parts"}},
		{Field: "id", From: []string{"secret"}},
	}, functionNamed(t, file, "NewUser").Sets)
}

func TestAFailureIsABranchThatLeavesWithAnErrorAndTheNamesItsConditionReads(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string, at, now time.Time) (User, error) {
	if id == "" {
		return User{}, fmt.Errorf("id")
	}
	if at.After(now) {
		return User{}, fmt.Errorf("moment")
	}
	return User{id: id, email: email}, nil
}
`)

	function := functionNamed(t, file, "NewUser")

	assert.Equal(t, []dddcheck.Failure{
		{Line: 17, DependsOn: dependsOn("id")},
		{Line: 20, DependsOn: dependsOn("at", "now")},
	}, function.Failures)
}

func TestABranchThatDoesNotLeaveIsNotAFailure(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string, started, created time.Time) (User, error) {
	if started.After(created) {
		started = created
	}
	if id == "" {
		return User{}, nil
	}
	return User{id: id}, nil
}
`)

	assert.Empty(t, functionNamed(t, file, "NewUser").Failures)
}

func TestABranchThatPanicsIsAFailureEvenWhenTheFunctionReturnsNoError(t *testing.T) {
	file := extractLoading(t, `func mustUser(id string) User {
	if id == "" {
		panic("id")
	}
	if id == "x" {
		return User{}
	}
	return User{id: id}
}
`)

	function := functionNamed(t, file, "mustUser")

	assert.Equal(t, []dddcheck.Failure{{Line: 17, DependsOn: dependsOn("id")}}, function.Failures)
}

func TestAnElseThatLeavesAndASwitchThatLeavesAreFailures(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string, kind int) (User, error) {
	if id != "" {
		kind++
	} else {
		return User{}, fmt.Errorf("id")
	}
	switch kind {
	case 1:
		return User{id: email}, nil
	default:
		return User{}, fmt.Errorf("kind %s", email)
	}
}
`)

	assert.Equal(t, []dddcheck.Failure{
		{Line: 17, DependsOn: dependsOn("id")},
		{Line: 22, DependsOn: dependsOn("kind")},
	}, functionNamed(t, file, "NewUser").Failures)
}

func TestTheErrorOfACallIsNotAParameterButTheCallIsAHandoffWhoseErrorIsPassedOn(t *testing.T) {
	file := extractLoading(t, `func NewUser(email string) (User, error) {
	value, err := parse(email)
	if err != nil {
		return User{}, err
	}
	return User{email: value}, nil
}

func parse(text string) (string, error) { return text, nil }
`)

	function := functionNamed(t, file, "NewUser")

	assert.Empty(t, function.Failures)
	assert.Equal(t, []dddcheck.Handoff{
		{Name: "parse", Line: 17, Plain: true, Arguments: []dddcheck.Dependence{dependsOn("email")}, ErrorPassed: true},
	}, function.Handoffs)
}

func TestACallInTheInitOfAnIfAndACallReturnedAsItIsPassTheirError(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string) (User, error) {
	if err := check(id); err != nil {
		return User{}, err
	}
	return build(id, email)
}

func check(text string) error { return nil }
func build(id, email string) (User, error) { return User{id: id, email: email}, nil }
`)

	assert.Equal(t, []dddcheck.Handoff{
		{Name: "check", Line: 17, Plain: true, Arguments: []dddcheck.Dependence{dependsOn("id")}, ErrorPassed: true},
		{Name: "build", Line: 20, Plain: true, Arguments: []dddcheck.Dependence{dependsOn("id"), dependsOn("email")}, ErrorPassed: true},
	}, functionNamed(t, file, "NewUser").Handoffs)
}

func TestACallWhoseErrorIsDroppedOrNotTestedIsNotPassedOn(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string) (User, error) {
	_ = check(id)
	value, err := parse(email)
	log(err)
	return User{email: value}, nil
}

func check(text string) error { return nil }
func parse(text string) (string, error) { return text, nil }
func log(err error) {}
`)

	handoffs := functionNamed(t, file, "NewUser").Handoffs

	for _, handoff := range handoffs {
		assert.False(t, handoff.ErrorPassed, handoff.Name)
	}
}

func TestACallToAnotherPackageOrAFunctionValueIsAHandoffOnlyWhenItsErrorIsPassedOn(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string, validate func(string) error) (User, error) {
	if err := validate(id); err != nil {
		return User{}, err
	}
	when, err := time.Parse("x", email)
	if err != nil {
		return User{}, err
	}
	time.Sleep(0)
	return User{created: when}, nil
}
`)

	assert.Equal(t, []dddcheck.Handoff{
		{Name: "validate", Line: 17, Arguments: []dddcheck.Dependence{dependsOn("id")}, ErrorPassed: true},
		{Name: "Parse", Line: 20, Arguments: []dddcheck.Dependence{{}, dependsOn("email")}, ErrorPassed: true},
	}, functionNamed(t, file, "NewUser").Handoffs)
}

func TestAMethodCalledOnTheObjectAlreadyBuiltIsAHandoffWithItsType(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (User, error) {
	created := User{id: id}
	if err := created.check(); err != nil {
		return User{}, err
	}
	return created, nil
}

func (u *User) check() error {
	if u.id == "" {
		return fmt.Errorf("id")
	}
	return nil
}
`)

	handoffs := functionNamed(t, file, "NewUser").Handoffs

	assert.Len(t, handoffs, 1)
	assert.Equal(t, "check", handoffs[0].Name)
	assert.Equal(t, dddcheck.TypeRef{Directory: "core/domain/model", Name: "User"}, handoffs[0].Receiver)
	assert.True(t, handoffs[0].ErrorPassed)
}

func TestWhatAMethodReadsOfItsReceiverIsRecordedAsFields(t *testing.T) {
	file := extractLoading(t, `func (u *User) check(now time.Time) error {
	if u.id == "" || u.created.After(now) {
		return fmt.Errorf("id")
	}
	return nil
}
`)

	assert.Equal(t, []dddcheck.Failure{
		{Line: 17, DependsOn: dddcheck.Dependence{Parameters: []string{"now"}, Fields: []string{"created", "id"}}},
	}, methodNamed(t, file, "check").Failures)
}

func TestAConditionOnAFieldOfTheObjectBeingBuiltReadsOnlyWhatWasSetInThatField(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string) (User, error) {
	created := User{id: id, email: email}
	if created.email == "" {
		return User{}, fmt.Errorf("email")
	}
	return created, nil
}
`)

	assert.Equal(t, []dddcheck.Dependence{dependsOn("email")}, failureDependencies(functionNamed(t, file, "NewUser").Callable))
}

func TestAClosureIsNotPartOfTheFunctionThatWritesIt(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (User, error) {
	option := func() error {
		if id == "" {
			return fmt.Errorf("id")
		}
		return nil
	}
	_ = option
	return User{id: id}, nil
}
`)

	assert.Empty(t, functionNamed(t, file, "NewUser").Failures)
}

func TestTheNameOfAParameterIsNotMistakenForTheKeyOfALiteral(t *testing.T) {
	file := extractLoading(t, `func NewUser(email, id string) User {
	return User{id: email, email: id}
}
`)

	assert.Equal(t, []dddcheck.FieldSet{
		{Field: "email", From: []string{"id"}},
		{Field: "id", From: []string{"email"}},
	}, functionNamed(t, file, "NewUser").Sets)
}

func TestAPositionalLiteralSetsNoFieldThatCanBeNamed(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string) User {
	created := User{id, email, time.Time{}}
	return created
}
`)

	assert.Empty(t, functionNamed(t, file, "NewUser").Sets)
}

func TestAValueFromABuiltinOrAConversionThatIsTestedIsAFailureOnItsParameter(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (User, error) {
	size := len(id)
	kind := Role(id)
	if size == 0 || kind == "" {
		return User{}, fmt.Errorf("id")
	}
	return User{id: id}, nil
}
`)

	function := functionNamed(t, file, "NewUser")

	assert.Equal(t, []dddcheck.Failure{{Line: 19, DependsOn: dependsOn("id")}}, function.Failures)
	for _, handoff := range function.Handoffs {
		assert.False(t, handoff.ErrorPassed, handoff.Name)
	}
}

func TestTheErrorOfACallThatReturnsOnlyAnErrorCarriesNoParameter(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string) (User, error) {
	err := check(id, email)
	if err != nil {
		return User{}, err
	}
	return User{id: id}, nil
}

func check(first, second string) error { return nil }
`)

	function := functionNamed(t, file, "NewUser")

	assert.Empty(t, function.Failures)
	assert.Equal(t, []dddcheck.Handoff{
		{Name: "check", Line: 17, Plain: true, Arguments: []dddcheck.Dependence{dependsOn("id"), dependsOn("email")}, ErrorPassed: true},
	}, function.Handoffs)
}

func TestAMethodOnAParameterWhoseErrorIsPassedOnIsAHandoffWithItsSubject(t *testing.T) {
	file := extractLoading(t, `func NewUser(email Role) (User, error) {
	if err := email.Validate(); err != nil {
		return User{}, err
	}
	return User{email: string(email)}, nil
}
`)

	handoffs := functionNamed(t, file, "NewUser").Handoffs

	assert.Len(t, handoffs, 1)
	assert.Equal(t, dependsOn("email"), handoffs[0].Subject)
	assert.True(t, handoffs[0].ErrorPassed)
}

func TestACallToThePackageWhoseErrorNobodyTestsIsStillAHandoffThatTheEngineCanFollow(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) User {
	must(id)
	return User{id: id}
}

func must(text string) {
	if text == "" {
		panic("text")
	}
}
`)

	assert.Equal(t, []dddcheck.Handoff{
		{Name: "must", Line: 17, Plain: true, Arguments: []dddcheck.Dependence{dependsOn("id")}},
	}, functionNamed(t, file, "NewUser").Handoffs)
}

func TestAReturnedCallInsideABranchPassesItsErrorWhenItIsTheOnlyResult(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string, legacy bool) (User, error) {
	if legacy {
		return build(id)
	}
	return User{id: id}, fmt.Errorf("x %s", id)
}

func build(id string) (User, error) { return User{id: id}, nil }
`)

	handoffs := functionNamed(t, file, "NewUser").Handoffs

	assert.True(t, handoffs[0].ErrorPassed)
	assert.Equal(t, "build", handoffs[0].Name)
}

func TestAReturnedCallInsideABranchOfAFunctionThatReturnsOnlyAnErrorPassesItOnlyWhenItIsOfThePackage(t *testing.T) {
	file := extractLoading(t, `func check(id string, legacy bool) error {
	if legacy {
		return validate(id)
	}
	if id == "x" {
		return fmt.Errorf("x %s", id)
	}
	return nil
}

func validate(id string) error { return nil }
`)

	handoffs := functionNamed(t, file, "check").Handoffs

	assert.Equal(t, "validate", handoffs[0].Name)
	assert.True(t, handoffs[0].ErrorPassed)
	assert.Equal(t, "Errorf", handoffs[1].Name)
	assert.False(t, handoffs[1].ErrorPassed)
	assert.True(t, handoffs[1].MaybePassed)
}

func TestTheLastResultOfAPackageCallThatIsNotAnErrorCarriesTheArguments(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (User, error) {
	value, ok := parse(id)
	if !ok {
		return User{}, fmt.Errorf("id")
	}
	return User{id: value}, nil
}

func parse(text string) (string, bool) { return text, text != "" }
`)

	assert.Equal(t, []dddcheck.Dependence{dependsOn("id")}, failureDependencies(functionNamed(t, file, "NewUser").Callable))
}

func TestAnArgumentThatIsACallMaySpreadOverSeveralParameters(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (User, error) {
	value := must(parse(id))
	return User{id: value}, nil
}

func parse(text string) (string, error) { return text, nil }
func must(value string, err error) string { return value }
`)

	handoffs := functionNamed(t, file, "NewUser").Handoffs

	assert.True(t, handoffs[0].Spread)
	assert.Equal(t, "must", handoffs[0].Name)
}

func TestAnErrorReplacedInABranchKeepsTheCallThatWasThereBefore(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string) (User, error) {
	err := check(id)
	if err == nil {
		err = check(email)
	}
	if err != nil {
		return User{}, err
	}
	return User{id: id}, nil
}

func check(text string) error { return nil }
`)

	handoffs := functionNamed(t, file, "NewUser").Handoffs

	assert.True(t, handoffs[0].ErrorPassed)
	assert.True(t, handoffs[1].ErrorPassed)
}

func TestAValueSetInABranchOnACheckedConditionPerhapsDependsOnIt(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (User, error) {
	ok := true
	if id == "" {
		ok = false
	}
	if !ok {
		return User{}, fmt.Errorf("id")
	}
	return User{id: id}, nil
}
`)

	assert.Equal(t, []dddcheck.Failure{
		{Line: 21, DependsOn: dddcheck.Dependence{MaybeParameters: []string{"id"}}},
	}, functionNamed(t, file, "NewUser").Failures[len(functionNamed(t, file, "NewUser").Failures)-1:])
}

func TestABareReturnOrAnAssignmentToTheNamedErrorIsPerhapsAFailure(t *testing.T) {
	file := extractLoading(t, `func NewUser(id, email string) (user User, err error) {
	defer func() {
		if email == "" {
			err = fmt.Errorf("email")
		}
	}()
	if id == "" {
		return
	}
	return User{id: id}, nil
}
`)

	assert.Equal(t, []dddcheck.Failure{
		{Line: 18, DependsOn: dddcheck.Dependence{MaybeParameters: []string{"email"}}},
		{Line: 22, DependsOn: dddcheck.Dependence{MaybeParameters: []string{"id"}}},
	}, functionNamed(t, file, "NewUser").Failures)
}

func TestAParenthesisedResultTypeStillYieldsTheLocalType(t *testing.T) {
	file := extractLoading(t, `func NewUser() ((User), error) { return User{}, nil }
`)

	assert.Equal(t, "User", functionNamed(t, file, "NewUser").Yields)
}

func TestTheInitOfASwitchBindsItsValuesBeforeTheTagIsRead(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (User, error) {
	switch kind := id; kind {
	case "":
		return User{}, fmt.Errorf("id")
	}
	return User{id: id}, nil
}
`)

	assert.Equal(t, []dddcheck.Failure{{Line: 17, DependsOn: dependsOn("id")}}, functionNamed(t, file, "NewUser").Failures)
}

func TestATypeSwitchThatLeavesIsAFailureOnWhatItInspects(t *testing.T) {
	file := extractLoading(t, `func NewUser(id any) (User, error) {
	switch value := id.(type) {
	case string:
		return User{id: value}, nil
	default:
		return User{}, fmt.Errorf("id")
	}
}

func Other(id any) (User, error) {
	switch kind := id; kind.(type) {
	case nil:
		return User{}, fmt.Errorf("id")
	}
	return User{}, nil
}
`)

	assert.Equal(t, []dddcheck.Failure{{Line: 17, DependsOn: dependsOn("id")}}, functionNamed(t, file, "NewUser").Failures)
	assert.Equal(t, []dddcheck.Failure{{Line: 26, DependsOn: dependsOn("id")}}, functionNamed(t, file, "Other").Failures)
}

func TestAReturnInsideAClosureOfABranchIsNotTheBranchLeaving(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (User, error) {
	if id == "" {
		later := func() error { return fmt.Errorf("id") }
		_ = later
	}
	return User{id: id}, nil
}
`)

	assert.Empty(t, functionNamed(t, file, "NewUser").Failures)
}

func TestAReturnInsideADeferredClosureDoesNotLeaveTheFunction(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (user User, err error) {
	defer func() {
		if id == "" {
			return
		}
	}()
	return User{id: id}, nil
}
`)

	assert.Empty(t, functionNamed(t, file, "NewUser").Failures)
}

func TestAFieldOfTheReceiverSetInABranchPerhapsDecidesTheFailure(t *testing.T) {
	file := extractLoading(t, `func (u *User) check() error {
	ok := true
	if u.id == "" {
		ok = false
	}
	if !ok {
		return fmt.Errorf("id")
	}
	return nil
}
`)

	failures := methodNamed(t, file, "check").Failures

	assert.Equal(t, []string{"id"}, failures[len(failures)-1].DependsOn.MaybeFields)
}

func TestAParenthesisedReturnedCallPassesItsError(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (User, error) {
	return (build(id))
}

func build(id string) (User, error) { return User{id: id}, nil }
`)

	assert.True(t, functionNamed(t, file, "NewUser").Handoffs[0].ErrorPassed)
}

func TestAValueFromAMapLiteralKeepsTheOriginOfWhatItHolds(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) (User, error) {
	held := map[string]string{"key": id}
	if held["key"] == "" {
		return User{}, fmt.Errorf("id")
	}
	return User{id: id}, nil
}
`)

	assert.Equal(t, []dddcheck.Failure{{Line: 18, DependsOn: dependsOn("id")}}, functionNamed(t, file, "NewUser").Failures)
}

func TestAssignmentsToANestedFieldOrToTheReceiverSetNoFieldOfTheBuiltType(t *testing.T) {
	file := extractLoading(t, `type Holder struct{ inner User }

func NewUser(id string) User {
	var holder Holder
	holder.inner.id = id
	return User{}
}

func (u *User) Rename(id string) User {
	u.id = id
	return *u
}
`)

	assert.Empty(t, functionNamed(t, file, "NewUser").Sets)
	assert.Empty(t, methodNamed(t, file, "Rename").Sets)
}

func TestAFieldAssignedOnAVariableDeclaredWithoutLiteralIsSetFromTheParameter(t *testing.T) {
	file := extractLoading(t, `func NewUser(id string) User {
	var created User
	created.id = id
	return created
}
`)

	assert.Equal(t, []dddcheck.FieldSet{{Field: "id", From: []string{"id"}}}, functionNamed(t, file, "NewUser").Sets)
}
