package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const (
	ruleD23      = "D23-loading-checks-less"
	userPackage  = "core/domain/model/user"
	userFile     = userPackage + "/user.go"
	otherPackage = "core/domain/model/other"
	userTypeName = "User"
	loaderLine   = 40
	creatorLine  = 20
	checkLine    = 22
)

func userRef() dddcheck.TypeRef {
	return dddcheck.TypeRef{Directory: userPackage, Name: userTypeName}
}

func parametersNamed(names ...string) []dddcheck.Parameter {
	parameters := make([]dddcheck.Parameter, 0, len(names))
	for _, name := range names {
		parameters = append(parameters, dddcheck.Parameter{Name: name})
	}
	return parameters
}

func producing(name string, line int, parameters []dddcheck.Parameter, sets []dddcheck.FieldSet, failures []dddcheck.Failure, handoffs ...dddcheck.Handoff) dddcheck.Function {
	return dddcheck.Function{Callable: dddcheck.Callable{
		Name: name, Line: line, Parameters: parameters, Yields: userTypeName, ReturnsError: true,
		Sets: sets, Failures: failures, Handoffs: handoffs,
	}}
}

func setting(field string, from ...string) dddcheck.FieldSet {
	return dddcheck.FieldSet{Field: field, From: from}
}

func failingOn(line int, parameters ...string) dddcheck.Failure {
	return dddcheck.Failure{Line: line, DependsOn: dddcheck.Dependence{Parameters: parameters}}
}

func passing(name string, args ...[]string) dddcheck.Handoff {
	handoff := dddcheck.Handoff{Name: name, Line: checkLine, Plain: true, ErrorPassed: true}
	for _, names := range args {
		handoff.Arguments = append(handoff.Arguments, dddcheck.Dependence{Parameters: names})
	}
	return handoff
}

func external(name string, args ...[]string) dddcheck.Handoff {
	handoff := passing(name, args...)
	handoff.Plain = false
	return handoff
}

func names(values ...string) []string { return values }

func userPackageFile(functions []dddcheck.Function, methods ...dddcheck.Method) dddcheck.File {
	return dddcheck.File{
		Path:      userFile,
		Types:     []dddcheck.Type{structType(userTypeName)},
		Functions: functions,
		Methods:   methods,
	}
}

func loadingFindings(files ...dddcheck.File) []dddcheck.Finding {
	return ruleFindings(dddcheckFindings(domainConfig(), files...), ruleD23)
}

func loaderOf(sets []dddcheck.FieldSet, failures []dddcheck.Failure, handoffs ...dddcheck.Handoff) dddcheck.Function {
	return producing("ReconstituteUser", loaderLine, parametersNamed("id", "email", "createdAt"), sets, failures, handoffs...)
}

func creatorOf(sets []dddcheck.FieldSet, failures []dddcheck.Failure, handoffs ...dddcheck.Handoff) dddcheck.Function {
	return producing("NewUser", creatorLine, parametersNamed("id", "email", "createdAt"), sets, failures, handoffs...)
}

func fieldSets() []dddcheck.FieldSet {
	return []dddcheck.FieldSet{setting("id", "id"), setting("email", "email"), setting("createdAt", "createdAt")}
}

func TestD23ALoaderThatDoesNotCheckWhatTheCreatorChecksIsReportedOnItsLineForThatField(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil)

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator, loader}))

	require.Len(t, findings, 1)
	assert.Equal(t, userFile, findings[0].Path)
	assert.Equal(t, loaderLine, findings[0].Line)
	assert.Equal(t, "ReconstituteUser(email)", findings[0].Symbol)
	assert.Contains(t, findings[0].Message, "NewUser")
}

func TestD23ALoaderThatChecksTheFieldInAnyWayIsNotReported(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email", "createdAt")})
	loader := loaderOf(fieldSets(), []dddcheck.Failure{failingOn(loaderLine+2, "email"), failingOn(loaderLine+3, "createdAt")})

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader})))
}

func TestD23ATestOnTwoParametersChecksBothFields(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email", "createdAt")})
	loader := loaderOf(fieldSets(), []dddcheck.Failure{failingOn(loaderLine+2, "email", "createdAt")})

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader})))
}

func TestD23OneFindingPerFieldNamedOnTheLoaderInOrder(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "id"), failingOn(checkLine+1, "email")})
	loader := loaderOf(fieldSets(), nil)

	assert.Equal(t,
		[]string{ruleD23 + ":ReconstituteUser(email)", ruleD23 + ":ReconstituteUser(id)"},
		summary(loadingFindings(userPackageFile([]dddcheck.Function{creator, loader}))))
}

func TestD23AFieldTheLoaderDoesNotReceiveIsNotCompared(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := producing("ReconstituteUser", loaderLine, parametersNamed("id", "createdAt"),
		[]dddcheck.FieldSet{setting("id", "id"), setting("createdAt", "createdAt")}, nil)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader})))
}

func TestD23AParameterOfTheCreatorThatEndsInNoFieldIsNotCompared(t *testing.T) {
	creator := creatorOf([]dddcheck.FieldSet{setting("id", "id"), setting("email", "email")}, []dddcheck.Failure{failingOn(checkLine, "createdAt")})
	loader := loaderOf(fieldSets(), nil)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader})))
}

func TestD23AFieldBuiltFromSeveralParametersIsCheckedWhenOneOfThemIs(t *testing.T) {
	creator := creatorOf([]dddcheck.FieldSet{setting("label", "id", "email")}, []dddcheck.Failure{failingOn(checkLine, "id")})
	loader := loaderOf([]dddcheck.FieldSet{setting("label", "id", "email")}, nil)

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator, loader}))

	assert.Equal(t, []string{ruleD23 + ":ReconstituteUser(label)"}, summary(findings))
}

func TestD23ATypeWithoutLoaderOrWithoutCreatorIsNotChecked(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator})))
	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{loader})))
}

func TestD23ACreatorOfAnotherTypeIsNotComparedWithTheLoader(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	creator.Yields = "Role"
	loader := loaderOf(fieldSets(), nil)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader})))
}

func TestD23AnyFunctionWithoutReceiverThatReturnsTheTypeIsACreator(t *testing.T) {
	filing := producing("FilePleading", creatorLine, parametersNamed("email"), []dddcheck.FieldSet{setting("email", "email")}, []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil)

	findings := loadingFindings(userPackageFile([]dddcheck.Function{filing, loader}))

	assert.Equal(t, []string{ruleD23 + ":ReconstituteUser(email)"}, summary(findings))
	assert.Contains(t, findings[0].Message, "FilePleading")
}

func TestD23ALoaderIsRecognisedByTheKeyAndTheDefaultPrefixes(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	for _, name := range []string{"Reconstitute", "reconstituteUser", "RestoreUser", "restore", "RehydrateUser", "rehydrate"} {
		loader := loaderOf(fieldSets(), nil)
		loader.Name = name

		assert.Len(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader})), 1, name)
	}
	other := loaderOf(fieldSets(), nil)
	other.Name = "LoadUser"
	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, other})))

	config := domainConfig()
	config.Loaders = []string{"Load"}
	assert.Len(t, ruleFindings(dddcheckFindings(config, userPackageFile([]dddcheck.Function{creator, other})), ruleD23), 1)
}

func TestD23AHelperChecksOnlyWhatItDoesWithTheArgumentItReceives(t *testing.T) {
	validate := producing("validate", 60, parametersNamed("first", "second"), nil, []dddcheck.Failure{failingOn(61, "first")})
	validate.Yields = ""
	creator := creatorOf(fieldSets(), nil, passing("validate", names("id"), names("email")))
	loader := loaderOf(fieldSets(), nil)

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator, loader, validate}))

	assert.Equal(t, []string{ruleD23 + ":ReconstituteUser(id)"}, summary(findings))
}

func TestD23AHelperThatChecksTheArgumentIsACheckInTheLoaderToo(t *testing.T) {
	validate := producing("validate", 60, parametersNamed("first", "second"), nil, []dddcheck.Failure{failingOn(61, "first")})
	validate.Yields = ""
	creator := creatorOf(fieldSets(), nil, passing("validate", names("id"), names("email")))
	loader := loaderOf(fieldSets(), nil, passing("validate", names("id"), names("email")))

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader, validate})))
}

func TestD23AHelperWhoseErrorIsNotPassedOnChecksNothingForTheCaller(t *testing.T) {
	validate := producing("validate", 60, parametersNamed("first"), nil, []dddcheck.Failure{failingOn(61, "first")})
	validate.Yields = ""
	ignored := passing("validate", names("id"))
	ignored.ErrorPassed = false
	creator := creatorOf(fieldSets(), nil, passing("validate", names("id")))
	loader := loaderOf(fieldSets(), nil, ignored)

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator, loader, validate}))

	assert.Equal(t, []string{ruleD23 + ":ReconstituteUser(id)"}, summary(findings))
}

func TestD23AHelperThatCanOnlyPanicChecksWhetherOrNotTheErrorIsPassed(t *testing.T) {
	must := producing("mustHave", 60, parametersNamed("value"), nil, []dddcheck.Failure{failingOn(61, "value")})
	must.Yields = ""
	must.ReturnsError = false
	quiet := passing("mustHave", names("id"))
	quiet.ErrorPassed = false
	creator := creatorOf(fieldSets(), nil, quiet)
	loader := loaderOf(fieldSets(), nil)

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator, loader, must}))

	assert.Equal(t, []string{ruleD23 + ":ReconstituteUser(id)"}, summary(findings))
}

func TestD23ACallThatCannotBeResolvedCountsAsCheckedOnlyWhenItsErrorIsPassedOn(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	passed := loaderOf(fieldSets(), nil, external("NewEmail", names("email")))
	ignored := external("NewEmail", names("email"))
	ignored.ErrorPassed = false
	dropped := loaderOf(fieldSets(), nil, ignored)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, passed})))
	assert.Len(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, dropped})), 1)
}

func TestD23ACreatorThatChecksThroughACallThatCannotBeResolvedStillCounts(t *testing.T) {
	creator := creatorOf(fieldSets(), nil, external("NewEmail", names("email")))
	loader := loaderOf(fieldSets(), nil)

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator, loader}))

	assert.Equal(t, []string{ruleD23 + ":ReconstituteUser(email)"}, summary(findings))
}

func checkMethod(line int, reads ...string) dddcheck.Method {
	return dddcheck.Method{
		Callable: dddcheck.Callable{
			Name: "check", Line: line, ReturnsError: true,
			Failures: []dddcheck.Failure{{Line: line + 1, DependsOn: dddcheck.Dependence{Fields: reads}}},
		},
		Owner: userTypeName,
	}
}

func onBuilt(name string) dddcheck.Handoff {
	return dddcheck.Handoff{Name: name, Line: checkLine, Receiver: userRef(), ErrorPassed: true}
}

func TestD23AMethodCalledOnTheObjectAlreadyBuiltChecksTheFieldsItReads(t *testing.T) {
	creator := creatorOf(fieldSets(), nil, onBuilt("check"))
	loader := loaderOf(fieldSets(), nil)

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator, loader}, checkMethod(80, "email")))

	assert.Equal(t, []string{ruleD23 + ":ReconstituteUser(email)"}, summary(findings))
}

func TestD23AMethodCheckInTheLoaderTooLeavesNothingToReport(t *testing.T) {
	creator := creatorOf(fieldSets(), nil, onBuilt("check"))
	loader := loaderOf(fieldSets(), nil, onBuilt("check"))

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader}, checkMethod(80, "email", "id"))))
}

func TestD23AMethodThatCallsAnotherMethodOnTheSameObjectCountsWhatTheOtherReads(t *testing.T) {
	outer := checkMethod(80, "id")
	outer.Name = "check"
	outer.Handoffs = []dddcheck.Handoff{onBuilt("checkEmail")}
	inner := checkMethod(90, "email")
	inner.Name = "checkEmail"
	creator := creatorOf(fieldSets(), nil, onBuilt("check"))
	loader := loaderOf(fieldSets(), nil)

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator, loader}, outer, inner))

	assert.Equal(t, []string{ruleD23 + ":ReconstituteUser(email)", ruleD23 + ":ReconstituteUser(id)"}, summary(findings))
}

func TestD23AMethodThatChecksAParameterOfItsOwnChecksTheArgument(t *testing.T) {
	method := checkMethod(80)
	method.Name = "validate"
	method.Parameters = parametersNamed("moment")
	method.Failures = []dddcheck.Failure{failingOn(81, "moment")}
	call := onBuilt("validate")
	call.Arguments = []dddcheck.Dependence{{Parameters: []string{"createdAt"}}}
	creator := creatorOf(fieldSets(), nil, call)
	loader := loaderOf(fieldSets(), nil)

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator, loader}, method))

	assert.Equal(t, []string{ruleD23 + ":ReconstituteUser(createdAt)"}, summary(findings))
}

func TestD23AHelperThatBuildsAndReturnsTheTypeIsACreatorAndSetsTheFieldsOfTheLoaderThatCallsIt(t *testing.T) {
	build := producing("build", 60, parametersNamed("id", "email", "createdAt"), fieldSets(), []dddcheck.Failure{failingOn(61, "email")})
	creator := creatorOf(nil, nil, passing("build", names("id"), names("email"), names("createdAt")))
	callingBuild := loaderOf(nil, nil, passing("build", names("id"), names("email"), names("createdAt")))
	direct := loaderOf(fieldSets(), nil)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, callingBuild, build})))

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator, direct, build}))

	assert.Equal(t, []string{ruleD23 + ":ReconstituteUser(email)"}, summary(findings))
}

func TestD23AHelperThatBuildsIsNotAFindingItself(t *testing.T) {
	build := producing("build", 60, parametersNamed("email"), []dddcheck.FieldSet{setting("email", "email")}, []dddcheck.Failure{failingOn(61, "email")})
	loader := loaderOf([]dddcheck.FieldSet{setting("email", "email")}, nil, passing("build", names("email")))

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{loader, build})))
}

func TestD23MethodsAreNeverCreatorsOrLoaders(t *testing.T) {
	method := dddcheck.Method{Callable: producing("ReconstituteUser", loaderLine, parametersNamed("email"), []dddcheck.FieldSet{setting("email", "email")}, nil).Callable, Owner: "Factory"}
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator}, method)))
}

func TestD23DoesNotMixPackagesOrLookOutsideTheDomain(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil)
	creatorFile := userPackageFile([]dddcheck.Function{creator})
	loaderFile := userPackageFile([]dddcheck.Function{loader})
	loaderFile.Path = otherPackage + "/user.go"
	outside := userPackageFile([]dddcheck.Function{creator, loader})
	outside.Path = "core/elsewhere/user.go"

	assert.Empty(t, loadingFindings(creatorFile, loaderFile))
	assert.Empty(t, loadingFindings(outside))
}

func TestD23FilesOfOnePackageAreReadTogether(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil)
	loaderFile := userPackageFile([]dddcheck.Function{loader})
	loaderFile.Path = userPackage + "/loading.go"
	loaderFile.Types = nil

	findings := loadingFindings(userPackageFile([]dddcheck.Function{creator}), loaderFile)

	require.Len(t, findings, 1)
	assert.Equal(t, userPackage+"/loading.go", findings[0].Path)
}

func TestD23CanBeDisabledAndAllowed(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil)
	file := userPackageFile([]dddcheck.Function{creator, loader})

	config := domainConfig()
	config.Disable = []string{ruleD23}
	assert.Empty(t, ruleFindings(dddcheckFindings(config, file), ruleD23))

	config = domainConfig()
	config.Allow = []dddcheck.Allowance{{Rule: ruleD23, Path: userPackage, Symbol: "ReconstituteUser(email)", Reason: "old rows"}}
	assert.Empty(t, ruleFindings(dddcheckFindings(config, file), ruleD23))
}

func TestD23ACycleBetweenHelpersTerminates(t *testing.T) {
	first := producing("first", 60, parametersNamed("value"), nil, nil, passing("second", names("value")))
	first.Yields = ""
	second := producing("second", 70, parametersNamed("value"), nil, nil, passing("first", names("value")))
	second.Yields = ""
	creator := creatorOf(fieldSets(), nil, passing("first", names("email")))
	loader := loaderOf(fieldSets(), nil)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader, first, second})))
}

func maybeFailing(line int, parameters ...string) dddcheck.Failure {
	return dddcheck.Failure{Line: line, DependsOn: dddcheck.Dependence{MaybeParameters: parameters}}
}

func TestD23ACheckThatMayBeOneCountsForTheLoaderButNotForTheCreator(t *testing.T) {
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), []dddcheck.Failure{maybeFailing(loaderLine+2, "email")})

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader})))

	maybeCreator := creatorOf(fieldSets(), []dddcheck.Failure{maybeFailing(checkLine, "email")})
	bare := loaderOf(fieldSets(), nil)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{maybeCreator, bare})))
}

func TestD23ACallWhoseErrorMayBePassedOnCountsForTheLoaderOnly(t *testing.T) {
	maybe := external("Join", names("email"))
	maybe.ErrorPassed = false
	maybe.MaybePassed = true
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil, maybe)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader})))

	maybeCreator := creatorOf(fieldSets(), nil, maybe)
	bare := loaderOf(fieldSets(), nil)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{maybeCreator, bare})))
}

func TestD23AMaybeDependenceOfAHelperCountsForTheLoaderOnlyThroughTheHelper(t *testing.T) {
	helper := producing("validate", 60, parametersNamed("value"), nil, []dddcheck.Failure{maybeFailing(61, "value")})
	helper.Yields = ""
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil, passing("validate", names("email")))

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader, helper})))
}

func TestD23AnArgumentThatIsACallChecksWhenAnyParameterOfTheCalleeIsChecked(t *testing.T) {
	must := producing("must", 60, parametersNamed("value", "failure"), nil, []dddcheck.Failure{failingOn(61, "failure")})
	must.Yields = ""
	spread := passing("must", names("email"))
	spread.Spread = true
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil, spread)

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader, must})))

	plain := loaderOf(fieldSets(), nil, passing("must", names("email")))

	assert.Len(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, plain, must})), 1)
}

func TestD23AnArgumentThatIsACallDoesNotCheckWhenNoParameterOfTheCalleeIsChecked(t *testing.T) {
	idle := producing("idle", 60, parametersNamed("value", "failure"), nil, nil)
	idle.Yields = ""
	spread := passing("idle", names("email"))
	spread.Spread = true
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil, spread)

	assert.Len(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader, idle})), 1)
}

func TestD23ExtraArgumentsAfterTheLastParameterCountAgainstTheLastOne(t *testing.T) {
	variadic := producing("validateAll", 60, parametersNamed("values"), nil, []dddcheck.Failure{failingOn(61, "values")})
	variadic.Yields = ""
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil, passing("validateAll", names("id"), names("email")))

	assert.Empty(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader, variadic})))
}

func TestD23AHelperWithoutParametersChecksNothingOfTheArguments(t *testing.T) {
	bare := producing("validateNothing", 60, nil, nil, nil)
	bare.Yields = ""
	creator := creatorOf(fieldSets(), []dddcheck.Failure{failingOn(checkLine, "email")})
	loader := loaderOf(fieldSets(), nil, passing("validateNothing", names("email")))

	assert.Len(t, loadingFindings(userPackageFile([]dddcheck.Function{creator, loader, bare})), 1)
}
