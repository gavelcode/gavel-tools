package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func modelFile(edit func(*dddcheck.File)) dddcheck.File { return fileIn("model", edit) }

func TestD2PublicFieldIsFlaggedOncePerType(t *testing.T) {
	file := modelFile(func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{structType("Plate",
			dddcheck.Field{Name: "Number", Public: true},
			dddcheck.Field{Name: "Region", Public: true},
		)}
	})

	assert.Equal(t, []string{"D2-public-field:Plate"}, check(t, domainConfig(), file))
}

func TestD2PrivateFieldsAreFine(t *testing.T) {
	file := modelFile(func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{structType("Plate", dddcheck.Field{Name: "number"})}
	})

	requireNone(t, domainConfig(), file)
}

func TestD2DoesNotApplyOutsideTheDomain(t *testing.T) {
	file := dddcheck.File{
		Path:  "core/application/plate.go",
		Types: []dddcheck.Type{structType("Plate", dddcheck.Field{Name: "Number", Public: true})},
	}

	requireNone(t, domainConfig(), file)
}

func TestD3MutatingMethodOfAValueObjectIsFlagged(t *testing.T) {
	file := fileIn("valueobjects", func(file *dddcheck.File) {
		file.Methods = []dddcheck.Method{
			{Callable: dddcheck.Callable{Name: "Add", Line: 9}, Owner: "Money", MutatesReceiver: true},
			{Callable: dddcheck.Callable{Name: "Plus", Line: 12}, Owner: "Money"},
		}
	})

	assert.Equal(t, []string{"D3-mutable-value-object:Money.Add"}, check(t, domainConfig(), file))
}

func TestD3AggregatesMayMutate(t *testing.T) {
	file := modelFile(func(file *dddcheck.File) {
		file.Methods = []dddcheck.Method{{Callable: dddcheck.Callable{Name: "Close"}, Owner: "Order", MutatesReceiver: true}}
	})

	requireNone(t, domainConfig(), file)
}

func TestD6BannedSuffixesAreFlaggedOnEveryKindOfType(t *testing.T) {
	file := modelFile(func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{
			{Name: "PlateManager", Kind: dddcheck.KindStruct},
			{Name: "PlateHelper", Kind: dddcheck.KindInterface},
			{Name: "PlateDto", Kind: dddcheck.KindEnum},
			{Name: "PlateUtil", Kind: dddcheck.KindAlias},
		}
	})

	assert.Equal(t, []string{
		"D6-banned-name:PlateManager",
		"D6-banned-name:PlateHelper",
		"D6-banned-name:PlateDto",
		"D6-banned-name:PlateUtil",
	}, check(t, domainConfig(), file))
}

func TestD6OrdinaryNamesAreFine(t *testing.T) {
	file := modelFile(func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{{Name: "Plate", Kind: dddcheck.KindStruct}, {Name: "Managerial", Kind: dddcheck.KindStruct}}
	})

	requireNone(t, domainConfig(), file)
}

func TestD6BannedSuffixesAreConfigurable(t *testing.T) {
	config := domainConfig()
	config.BannedSuffixes = []string{"Record"}
	file := modelFile(func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{{Name: "PlateManager"}, {Name: "PlateRecord"}}
	})

	assert.Equal(t, []string{"D6-banned-name:PlateRecord"}, check(t, config, file))
}

func TestD9SerialisationMarkersOnFieldsAndTypesAreFlaggedOncePerType(t *testing.T) {
	file := modelFile(func(file *dddcheck.File) {
		file.Types = []dddcheck.Type{
			structType("Plate",
				dddcheck.Field{Name: "number", Line: 4, SerialisationMarker: true},
				dddcheck.Field{Name: "region", Line: 5, SerialisationMarker: true},
			),
			{Name: "Kind", Kind: dddcheck.KindEnum, Line: 9, SerialisationMarker: true},
		}
	})

	findings := dddcheck.Check(domainConfig(), []dddcheck.File{file})

	assert.Equal(t, []string{"D9-serde-in-domain:Plate", "D9-serde-in-domain:Kind"}, summary(findings))
	assert.Equal(t, 4, findings[0].Line)
}

func TestD9SerialisationImportIsFlagged(t *testing.T) {
	file := modelFile(func(file *dddcheck.File) {
		file.Serialisation = []dddcheck.SerialisationDependency{{Path: "encoding/json", Line: 4}}
	})

	findings := dddcheck.Check(domainConfig(), []dddcheck.File{file})

	assert.Equal(t, []string{"D9-serde-in-domain:encoding/json"}, summary(findings))
	assert.Equal(t, 4, findings[0].Line)
}
