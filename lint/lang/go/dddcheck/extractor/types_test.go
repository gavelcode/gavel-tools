package extractor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func TestStructFieldsCarryNameLineAndVisibility(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Plate struct {\n\tNumber string\n\tregion  string\n}\n")

	plate := typeNamed(t, file, "Plate")

	assert.Equal(t, dddcheck.KindStruct, plate.Kind)
	assert.Equal(t, 3, plate.Line)
	assert.True(t, plate.CarriesData)
	assert.Equal(t, []dddcheck.Field{
		{Name: "Number", Line: 4, Public: true, RawText: true},
		{Name: "region", Line: 5, RawText: true},
	}, plate.Fields)
}

func TestEmptyStructCarriesNoData(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Pricing struct{}\n")

	assert.False(t, typeNamed(t, file, "Pricing").CarriesData)
}

func TestEmbeddedFieldIsNamedAfterItsType(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Plate struct {\n\t*Base\n\tfmt.Stringer\n}\n")

	fields := typeNamed(t, file, "Plate").Fields

	require.Len(t, fields, 2)
	assert.Equal(t, "Base", fields[0].Name)
	assert.True(t, fields[0].Public)
	assert.Equal(t, "Stringer", fields[1].Name)
}

func TestInterfaceHasKindInterfaceAndNoFields(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Orders interface {\n\tSave() error\n}\n")

	orders := typeNamed(t, file, "Orders")

	assert.Equal(t, dddcheck.KindInterface, orders.Kind)
	assert.False(t, orders.CarriesData)
}

func TestNamedNonStructTypesAreAliasesWithoutFields(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Status int\n\ntype Names []string\n\ntype Alias = Plate\n")

	for _, name := range []string{"Status", "Names", "Alias"} {
		declared := typeNamed(t, file, name)
		assert.Equal(t, dddcheck.KindAlias, declared.Kind, name)
		assert.Empty(t, declared.Fields, name)
		assert.False(t, declared.CarriesData, name)
	}
}

func TestGroupedTypeDeclarationsAreAllExtractedWithTheirOwnLines(t *testing.T) {
	file := extractOne(t, "package model\n\ntype (\n\tFirst struct{}\n\tSecond interface{}\n)\n")

	assert.Equal(t, 4, typeNamed(t, file, "First").Line)
	assert.Equal(t, 5, typeNamed(t, file, "Second").Line)
}

func TestStructTagsWithSerialisationKeysMarkTheField(t *testing.T) {
	tagged := []string{"json", "yaml", "xml", "db", "bson", "toml"}
	for _, key := range tagged {
		source := "package model\n\ntype Plate struct {\n\tnumber string `" + key + `:"number"` + "`\n}\n"

		plate := typeNamed(t, extractOne(t, source), "Plate")

		assert.True(t, plate.Fields[0].SerialisationMarker, key)
	}
}

func TestOtherStructTagsDoNotMarkTheField(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Plate struct {\n\tnumber string `validate:\"required\" json_not:\"x\"`\n}\n")

	assert.False(t, typeNamed(t, file, "Plate").Fields[0].SerialisationMarker)
}

func TestSerialisationImportsAreRecordedWithTheirLine(t *testing.T) {
	source := "package model\n\nimport (\n\t\"database/sql\"\n\t\"encoding/json\"\n\t\"encoding/xml\"\n\t\"gopkg.in/yaml.v3\"\n\t\"fmt\"\n)\n"

	file := extractOne(t, source)

	assert.Equal(t, []dddcheck.SerialisationDependency{
		{Path: "database/sql", Line: 4},
		{Path: "encoding/json", Line: 5},
		{Path: "encoding/xml", Line: 6},
		{Path: "gopkg.in/yaml.v3", Line: 7},
	}, file.Serialisation)
}

func TestTopLevelConstAndVarNamesBecomeValues(t *testing.T) {
	file := extractOne(t, "package model\n\nvar ErrMissing = errors.New(\"x\")\n\nconst (\n\tOpen Status = iota\n\tClosed\n)\n")

	assert.Equal(t, []dddcheck.Value{
		{Name: "ErrMissing", Line: 3},
		{Name: "Open", Line: 6},
		{Name: "Closed", Line: 7},
	}, file.Values)
}

func TestBlankIdentifiersAreNotValues(t *testing.T) {
	file := extractOne(t, "package model\n\nvar _ Orders = (*memory)(nil)\n")

	assert.Empty(t, file.Values)
}

func reachesOf(t *testing.T, declaration, name string) []dddcheck.TypeRef {
	t.Helper()
	file := extractOne(t, "package model\n\nimport \"example.test/other\"\n\ntype Holder struct {\n\tField "+declaration+"\n}\n")
	return fieldNamed(t, typeNamed(t, file, "Holder"), name).Reaches
}

func local(name string) dddcheck.TypeRef {
	return dddcheck.TypeRef{Directory: "core/domain/model", Name: name}
}

func TestAFieldReachesTheNamedTypesInsideItsComposites(t *testing.T) {
	cases := map[string][]dddcheck.TypeRef{
		"Item":                    {local("Item")},
		"*Item":                   {local("Item")},
		"[]Item":                  {local("Item")},
		"[]*Item":                 {local("Item")},
		"[3]Item":                 {local("Item")},
		"[][]Item":                {local("Item")},
		"map[string]Item":         {local("Item")},
		"map[Key]Item":            {local("Key"), local("Item")},
		"map[string][]*Item":      {local("Item")},
		"Page[Item]":              {local("Page"), local("Item")},
		"Pair[Left, Right]":       {local("Pair"), local("Left"), local("Right")},
		"(Item)":                  {local("Item")},
		"string":                  nil,
		"[]string":                nil,
		"map[string]int":          nil,
		"func(Item) Item":         nil,
		"chan Item":               nil,
		"other.Item":              {{Directory: "example.test/other", Name: "Item"}},
		"[]other.Item":            {{Directory: "example.test/other", Name: "Item"}},
		"struct{ Inner Item }":    nil,
		"interface{ Get() Item }": nil,
	}
	for declaration, expected := range cases {
		t.Run(declaration, func(t *testing.T) {
			assert.Equal(t, expected, reachesOf(t, declaration, "Field"))
		})
	}
}

func TestAnEmbeddedFieldReachesItsType(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Holder struct {\n\tItem\n}\n")

	assert.Equal(t, []dddcheck.TypeRef{local("Item")}, fieldNamed(t, typeNamed(t, file, "Holder"), "Item").Reaches)
}
