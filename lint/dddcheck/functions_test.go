package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func freeFunction(name, returned string, parameters ...dddcheck.Parameter) dddcheck.Function {
	return dddcheck.Function{
		Callable: dddcheck.Callable{Name: name, Line: 6, ReturnedType: returned, Parameters: parameters},
		Public:   true,
	}
}

func rawParameter(name string) dddcheck.Parameter {
	return dddcheck.Parameter{Name: name, Line: 6, RawPrimitive: true}
}

func twoFieldPlate() dddcheck.Type {
	return structType("Plate", dddcheck.Field{Name: "number"}, dddcheck.Field{Name: "region"})
}

func TestD7PublicFreeFunctionOutsideServicesIsFlagged(t *testing.T) {
	source := modelFile(func(source *dddcheck.File) {
		source.Functions = []dddcheck.Function{freeFunction("Compute", "")}
	})

	assert.Equal(t, []string{"D7-free-function:Compute"}, check(t, domainConfig(), source))
}

func TestD7PrivateFunctionsServiceFunctionsAndConstructorsAreFine(t *testing.T) {
	private := freeFunction("compute", "")
	private.Public = false
	requireNone(t, domainConfig(),
		modelFile(func(source *dddcheck.File) {
			source.Functions = []dddcheck.Function{private, freeFunction("NewPlate", "Plate")}
		}),
		fileIn("service", func(source *dddcheck.File) {
			source.Functions = []dddcheck.Function{freeFunction("Compute", "")}
		}),
	)
}

func TestD7FunctionReturningADeclaredTypeIsAConstructorWhateverItsName(t *testing.T) {
	source := modelFile(func(source *dddcheck.File) {
		source.Functions = []dddcheck.Function{
			freeFunction("WithMinResolved", "Option"),
			freeFunction("Hydrate", "Plate"),
		}
	})

	requireNone(t, domainConfig(), source)
}

func TestD8RawParametersOfAMultiFieldTypeFactoryAreFlaggedOnePerParameter(t *testing.T) {
	source := modelFile(func(source *dddcheck.File) {
		source.Types = []dddcheck.Type{twoFieldPlate()}
		source.Functions = []dddcheck.Function{freeFunction("NewPlate", "Plate",
			rawParameter("number"),
			dddcheck.Parameter{Name: "region", Line: 6},
			rawParameter("digits"),
		)}
		source.Methods = []dddcheck.Method{{
			Callable: dddcheck.Callable{Name: "FromCents", Line: 9, ReturnedType: "Plate", Parameters: []dddcheck.Parameter{{Name: "cents", Line: 9, RawPrimitive: true}}},
			Owner:    "Money",
		}}
	})

	assert.Equal(t, []string{
		"D8-raw-factory-parameter:NewPlate(number)",
		"D8-raw-factory-parameter:NewPlate(digits)",
		"D8-raw-factory-parameter:Money.FromCents(cents)",
	}, check(t, domainConfig(), source))
}

func TestD8DoesNotFireWhenTheReturnedTypeWrapsAPrimitive(t *testing.T) {
	wrappers := []dddcheck.Type{
		{Name: "Plate", Kind: dddcheck.KindAlias},
		{Name: "Plate", Kind: dddcheck.KindEnum},
		structType("Plate", dddcheck.Field{Name: "number"}),
	}
	for _, wrapper := range wrappers {
		source := modelFile(func(source *dddcheck.File) {
			source.Types = []dddcheck.Type{wrapper}
			source.Functions = []dddcheck.Function{freeFunction("NewPlate", "Plate", rawParameter("number"))}
		})

		requireNone(t, domainConfig(), source)
	}
}

func TestD8DoesNotFireForATypeLivingInAValueObjectsDirectory(t *testing.T) {
	source := fileIn("valueobjects", func(source *dddcheck.File) {
		source.Types = []dddcheck.Type{twoFieldPlate()}
		source.Functions = []dddcheck.Function{freeFunction("NewPlate", "Plate", rawParameter("number"))}
	})

	requireNone(t, domainConfig(), source)
}

func TestD8ResolvesTheReturnedTypeAcrossFilesOfTheSameDirectory(t *testing.T) {
	declaring := dddcheck.File{Path: "core/domain/model/plate.go", Types: []dddcheck.Type{twoFieldPlate()}}
	constructing := dddcheck.File{
		Path:      "core/domain/model/factory.go",
		Functions: []dddcheck.Function{freeFunction("NewPlate", "Plate", rawParameter("number"))},
	}

	assert.Equal(t, []string{"D8-raw-factory-parameter:NewPlate(number)"}, check(t, domainConfig(), constructing, declaring))
}

func TestD8FiresWhenTheReturnedTypeCannotBeResolved(t *testing.T) {
	source := modelFile(func(source *dddcheck.File) {
		source.Functions = []dddcheck.Function{freeFunction("NewPlate", "Plate", rawParameter("number"))}
	})

	assert.Equal(t, []string{"D8-raw-factory-parameter:NewPlate(number)"}, check(t, domainConfig(), source))
}

func TestD8OrdinaryFunctionsAndFunctionsReturningNoDeclaredTypeAreNotChecked(t *testing.T) {
	source := modelFile(func(source *dddcheck.File) {
		source.Types = []dddcheck.Type{twoFieldPlate()}
		source.Functions = []dddcheck.Function{
			freeFunction("Reconstitute", "Plate", rawParameter("number")),
			freeFunction("NewNothing", "", rawParameter("number")),
		}
	})

	assert.Equal(t, []string{"D7-free-function:NewNothing"}, check(t, domainConfig(), source))
}

func TestD8FactoriesAreConfigurable(t *testing.T) {
	config := domainConfig()
	config.Factories = []string{"Build"}
	source := modelFile(func(source *dddcheck.File) {
		source.Types = []dddcheck.Type{twoFieldPlate()}
		source.Functions = []dddcheck.Function{
			freeFunction("BuildPlate", "Plate", rawParameter("number")),
			freeFunction("NewPlate", "Plate", rawParameter("number")),
		}
	})

	assert.Equal(t, []string{"D8-raw-factory-parameter:BuildPlate(number)"}, check(t, config, source))
}

func TestDisabledRulesDoNotFire(t *testing.T) {
	config := domainConfig()
	config.Disable = []string{"D2-public-field", "D7-free-function"}
	source := modelFile(func(source *dddcheck.File) {
		source.Types = []dddcheck.Type{structType("Plate", dddcheck.Field{Name: "Number", Public: true})}
		source.Functions = []dddcheck.Function{freeFunction("Compute", "")}
	})

	requireNone(t, config, source)
}

func TestNoDomainDeclaredMeansNoFindings(t *testing.T) {
	source := modelFile(func(source *dddcheck.File) {
		source.Types = []dddcheck.Type{structType("Plate", dddcheck.Field{Name: "Number", Public: true})}
	})

	requireNone(t, dddcheck.Config{}.WithDefaults(), source)
}

func TestFindingsAreOrderedByPathThenLineThenRule(t *testing.T) {
	later := dddcheck.File{Path: "core/domain/model/b.go", Types: []dddcheck.Type{{Name: "BManager", Line: 2}}}
	earlier := dddcheck.File{Path: "core/domain/model/a.go", Types: []dddcheck.Type{{Name: "AManager", Line: 7}, {Name: "ZManager", Line: 3}}}

	findings := dddcheck.Check(domainConfig(), []dddcheck.File{later, earlier})

	assert.Equal(t, []string{"D6-banned-name:ZManager", "D6-banned-name:AManager", "D6-banned-name:BManager"}, summary(findings))
}
