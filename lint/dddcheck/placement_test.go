package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func declaringFunction() func(*dddcheck.File) {
	return func(file *dddcheck.File) {
		file.Functions = []dddcheck.Function{{Callable: dddcheck.Callable{Name: "helper", Line: 4}}}
	}
}

func TestD1FileOutsideTheRoleDirectoriesIsFlaggedByItsStem(t *testing.T) {
	file := fileIn("plate", declaringFunction())

	assert.Equal(t, []string{"D1-role-folder:thing"}, check(t, domainConfig(), file))
}

func TestD1FileInsideARoleDirectoryAtAnyDepthIsFine(t *testing.T) {
	requireNone(t, domainConfig(),
		fileIn("model", declaringFunction()),
		fileIn("casefile/model/deep", declaringFunction()),
		fileIn("iam/service", declaringFunction()),
	)
}

func TestD1FileThatDeclaresNothingIsExempt(t *testing.T) {
	requireNone(t, domainConfig(), fileIn("plate", func(*dddcheck.File) {}))
}

func TestD1DoesNotApplyOutsideTheDomain(t *testing.T) {
	file := dddcheck.File{Path: "core/application/thing.go"}
	declaringFunction()(&file)

	requireNone(t, domainConfig(), file)
}

func TestD1IsSkippedWhenNoRoleHasDirectories(t *testing.T) {
	config := dddcheck.Config{Domain: []string{"core/domain/..."}}.WithDefaults()

	requireNone(t, config, fileIn("plate", declaringFunction()))
}

func TestD1RoleDirectoryAboveTheDomainRootDoesNotCount(t *testing.T) {
	config := domainConfig()
	config.Domain = []string{"model/domain/..."}
	file := dddcheck.File{Path: "model/domain/plate/thing.go"}
	declaringFunction()(&file)

	assert.Equal(t, []string{"D1-role-folder:thing"}, check(t, config, file))
}

func TestD1InnermostRoleDirectoryWins(t *testing.T) {
	config := domainConfig()
	file := fileIn("model/valueobjects", func(file *dddcheck.File) {
		file.Methods = []dddcheck.Method{{Callable: dddcheck.Callable{Name: "Set"}, Owner: "Money", MutatesReceiver: true}}
	})

	assert.Equal(t, []string{"D3-mutable-value-object:Money.Set"}, check(t, config, file))
}

func TestD4RepositoryDirectoryMayHoldOnlyInterfaces(t *testing.T) {
	file := fileIn("repositories", func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{
			{Name: "Orders", Kind: dddcheck.KindInterface, Line: 3},
			{Name: "memory", Kind: dddcheck.KindStruct, Line: 5},
			{Name: "Status", Kind: dddcheck.KindAlias, Line: 6},
		}
		file.Functions = []dddcheck.Function{{Callable: dddcheck.Callable{Name: "Build", Line: 7}}}
		file.Values = []dddcheck.Value{{Name: "ErrMissing", Line: 8}}
	})

	assert.Equal(t, []string{
		"D4-repository-only-traits:memory",
		"D4-repository-only-traits:Status",
		"D4-repository-only-traits:Build",
		"D4-repository-only-traits:ErrMissing",
	}, check(t, domainConfig(), file))
}

func TestD4InterfacesOnlyIsFine(t *testing.T) {
	file := fileIn("repositories", func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{{Name: "Orders", Kind: dddcheck.KindInterface}}
	})

	requireNone(t, domainConfig(), file)
}

func TestD4DoesNotApplyOutsideRepositories(t *testing.T) {
	file := fileIn("model", func(file *dddcheck.File) {
		file.Values = []dddcheck.Value{{Name: "ErrMissing", Line: 8}}
	})

	requireNone(t, domainConfig(), file)
}

func TestD5ServiceTypeCarryingDataIsFlagged(t *testing.T) {
	file := fileIn("service", func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{structType("Pricing", dddcheck.Field{Name: "rate"})}
	})

	assert.Equal(t, []string{"D5-service-without-data:Pricing"}, check(t, domainConfig(), file))
}

func TestD5StatelessServicesAndInterfacesAreFine(t *testing.T) {
	file := fileIn("service", func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{
			structType("Pricing"),
			{Name: "Rates", Kind: dddcheck.KindInterface},
		}
	})

	requireNone(t, domainConfig(), file)
}

func TestD5DataInAnAggregateIsFine(t *testing.T) {
	file := fileIn("model", func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{structType("Order", dddcheck.Field{Name: "total"})}
	})

	requireNone(t, domainConfig(), file)
}

func kernelConfig() dddcheck.Config {
	config := domainConfig()
	config.Kernel = []string{"core/domain/shared/..."}
	return config
}

func TestKernelFilesAreExemptFromD1ButStillCheckedByTheOtherRules(t *testing.T) {
	source := dddcheck.File{
		Path:      "core/domain/shared/failure/failure.go",
		Functions: []dddcheck.Function{{Callable: dddcheck.Callable{Name: "Compute", Line: 4}, Public: true}},
		Types:     []dddcheck.Type{structType("Plate", dddcheck.Field{Name: "Number", Public: true})},
	}

	assert.Equal(t, []string{"D2-public-field:Plate", "D7-free-function:Compute"}, check(t, kernelConfig(), source))
}

func TestKernelFilesAreExemptFromRoleBasedRules(t *testing.T) {
	source := dddcheck.File{
		Path:   "core/domain/shared/valueobjects/money.go",
		Values: []dddcheck.Value{{Name: "ErrBad", Line: 3}},
		Methods: []dddcheck.Method{
			{Callable: dddcheck.Callable{Name: "Add", Line: 5}, Owner: "Money", MutatesReceiver: true},
		},
	}

	requireNone(t, kernelConfig(), source)
}

func TestKernelOutsideTheDomainPatternsIsStillDomain(t *testing.T) {
	config := domainConfig()
	config.Kernel = []string{"pkg/kernel/..."}
	source := dddcheck.File{Path: "pkg/kernel/plate.go", Types: []dddcheck.Type{{Name: "PlateManager", Line: 3}}}

	assert.Equal(t, []string{"D6-banned-name:PlateManager"}, check(t, config, source))
}

func TestWithoutAKernelSharedFilesAreSubjectToD1(t *testing.T) {
	source := dddcheck.File{
		Path:      "core/domain/shared/failure/failure.go",
		Functions: []dddcheck.Function{{Callable: dddcheck.Callable{Name: "helper", Line: 4}}},
	}

	assert.Equal(t, []string{"D1-role-folder:failure"}, check(t, domainConfig(), source))
}
