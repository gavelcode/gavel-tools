package extractor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
	"github.com/gavelcode/gavel-tools/lint/lang/go/dddcheck/extractor"
)

func TestFreeFunctionsRecordPublicityLineAndDeclaredResult(t *testing.T) {
	source := "package model\n\ntype Plate struct{}\n\nfunc NewPlate() (*Plate, error) { return nil, nil }\n\nfunc helper() int { return 1 }\n\nfunc Compute() string { return \"\" }\n"

	file := extractOne(t, source)

	constructor := functionNamed(t, file, "NewPlate")
	assert.True(t, constructor.Public)
	assert.Equal(t, 5, constructor.Line)
	assert.NotEmpty(t, constructor.ReturnedType)
	assert.False(t, functionNamed(t, file, "helper").Public)
	assert.Empty(t, functionNamed(t, file, "Compute").ReturnedType)
}

func TestDeclaredResultTypesAreResolvedAcrossFilesOfTheSameDirectory(t *testing.T) {
	files := extractAll(t,
		extractor.Source{Path: "core/domain/model/plate.go", Content: []byte("package model\n\ntype Plate struct{}\n")},
		extractor.Source{Path: "core/domain/model/factory.go", Content: []byte("package model\n\nfunc NewPlate() Plate { return Plate{} }\n")},
		extractor.Source{Path: "core/domain/other/factory.go", Content: []byte("package other\n\nfunc NewPlate() Plate { return Plate{} }\n")},
	)

	assert.NotEmpty(t, functionNamed(t, files[1], "NewPlate").ReturnedType)
	assert.Empty(t, functionNamed(t, files[2], "NewPlate").ReturnedType)
}

func TestSliceResultOfADeclaredTypeCountsAsDeclared(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Plate struct{}\n\nfunc All() []Plate { return nil }\n")

	assert.NotEmpty(t, functionNamed(t, file, "All").ReturnedType)
}

func TestMethodsRecordOwnerFromValueAndPointerReceivers(t *testing.T) {
	source := "package model\n\ntype Plate struct{ number string }\n\nfunc (plate Plate) Number() string { return plate.number }\n\nfunc (plate *Plate) Clone() *Plate { return plate }\n"

	file := extractOne(t, source)

	assert.Equal(t, "Plate", methodNamed(t, file, "Number").Owner)
	assert.Equal(t, "Plate", methodNamed(t, file, "Clone").Owner)
	assert.NotEmpty(t, methodNamed(t, file, "Clone").ReturnedType)
	assert.Empty(t, file.Functions)
}

func TestGenericReceiverOwnerIsTheBaseTypeName(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Box[T any] struct{ item T }\n\nfunc (box *Box[T]) Put(item T) { box.item = item }\n")

	method := methodNamed(t, file, "Put")

	assert.Equal(t, "Box", method.Owner)
	assert.True(t, method.MutatesReceiver)
}

func TestReceiverMutation(t *testing.T) {
	cases := map[string]struct {
		receiver string
		body     string
		mutates  bool
	}{
		"field assignment":              {"*Money", "money.cents = 5", true},
		"field increment":               {"*Money", "money.cents++", true},
		"field decrement":               {"*Money", "money.cents--", true},
		"field compound assignment":     {"*Money", "money.cents += 5", true},
		"nested field assignment":       {"*Money", "money.inner.cents = 5", true},
		"whole value assignment":        {"*Money", "*money = Money{}", true},
		"index assignment on field":     {"*Money", "money.parts[0] = 5", true},
		"assignment inside a branch":    {"*Money", "if money.cents > 0 {\n\t\tmoney.cents = 0\n\t}", true},
		"pointer receiver reading only": {"*Money", "_ = money.cents", false},
		"pointer receiver local only":   {"*Money", "cents := money.cents\n\tcents++\n\t_ = cents", false},
		"value receiver assignment":     {"Money", "money.cents = 5", false},
		"assignment to another value":   {"*Money", "other := &Money{}\n\tother.cents = 5", false},
		"blank receiver":                {"*Money", "_ = 1", false},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			source := "package valueobjects\n\ntype Money struct {\n\tcents int\n\tinner *Money\n\tparts []int\n}\n\nfunc (money " + testCase.receiver + ") Touch() {\n\t" + testCase.body + "\n}\n"

			file := extractOne(t, source)

			assert.Equal(t, testCase.mutates, methodNamed(t, file, "Touch").MutatesReceiver)
		})
	}
}

func TestUnnamedReceiverNeverMutates(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Money struct{ cents int }\n\nfunc (*Money) Touch() {}\n")

	assert.False(t, methodNamed(t, file, "Touch").MutatesReceiver)
}

func TestRawPrimitiveParameters(t *testing.T) {
	source := "package model\n\ntype Plate struct{}\n\ntype Region string\n\nfunc NewPlate(number string, ok bool, size int, ratio float32, id uint64, letter rune, octet byte, raw []byte, names []string, ref *string, region Region, other Plate, sizes [4]int, later ...int) Plate { return Plate{} }\n"

	file := extractOne(t, source)

	flagged := map[string]bool{}
	for _, parameter := range functionNamed(t, file, "NewPlate").Parameters {
		flagged[parameter.Name] = parameter.RawPrimitive
	}
	assert.Equal(t, map[string]bool{
		"number": true, "ok": true, "size": true, "ratio": true, "id": true, "letter": true, "octet": true,
		"raw": true, "names": true, "ref": true, "region": false, "other": false, "later": true, "sizes": true,
	}, flagged)
}

func TestGroupedParametersAreExpandedAndUnnamedOnesGetABlankName(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Plate struct{}\n\nfunc NewPlate(first, second string, _ int) Plate { return Plate{} }\n\nfunc Unnamed(string) {}\n")

	parameters := functionNamed(t, file, "NewPlate").Parameters

	require.Len(t, parameters, 3)
	assert.Equal(t, "first", parameters[0].Name)
	assert.Equal(t, "second", parameters[1].Name)
	assert.Equal(t, "_", parameters[2].Name)
	assert.Equal(t, 5, parameters[0].Line)
	assert.Equal(t, "_", functionNamed(t, file, "Unnamed").Parameters[0].Name)
}

func TestParametersOfMethodsAreExtractedWithoutTheReceiver(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Money struct{ cents int }\n\nfunc (money Money) Plus(cents int) Money { return money }\n")

	assert.Equal(t, []dddcheck.Parameter{{Name: "cents", Line: 5, RawPrimitive: true}}, methodNamed(t, file, "Plus").Parameters)
}

func TestQualifiedResultTypesAreNeverDeclaredLocally(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Reader struct{}\n\nfunc Open() io.Reader { return nil }\n\nfunc OpenAll() ([]*Reader, error) { return nil, nil }\n")

	assert.Empty(t, functionNamed(t, file, "Open").ReturnedType)
	assert.NotEmpty(t, functionNamed(t, file, "OpenAll").ReturnedType)
}

func TestMultiParameterGenericReceiverOwnerIsTheBaseTypeName(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Pair[K comparable, V any] struct{ key K }\n\nfunc (pair *Pair[K, V]) Rekey(key K) { pair.key = key }\n")

	assert.Equal(t, "Pair", methodNamed(t, file, "Rekey").Owner)
}

func TestParenthesisedAndQualifiedTypesAreNotRawUnlessPrimitive(t *testing.T) {
	file := extractOne(t, "package model\n\nfunc Use(text (string), reader io.Reader, anything any, fail error) {}\n")

	flagged := map[string]bool{}
	for _, parameter := range functionNamed(t, file, "Use").Parameters {
		flagged[parameter.Name] = parameter.RawPrimitive
	}
	assert.Equal(t, map[string]bool{"text": true, "reader": false, "anything": false, "fail": false}, flagged)
}

func TestEmbeddedQualifiedAndGenericFieldsAreNamedAfterTheirType(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Plate struct {\n\tsync.Mutex\n\tBox[int]\n\tPair[int, string]\n}\n")

	names := []string{}
	for _, field := range typeNamed(t, file, "Plate").Fields {
		names = append(names, field.Name)
	}
	assert.Equal(t, []string{"Mutex", "Box", "Pair"}, names)
}

func TestParenthesisedPointerReceiverIsStillAPointerReceiver(t *testing.T) {
	file := extractOne(t, "package model\n\ntype Plate struct{ number string }\n\nfunc (plate (*Plate)) Reset() { plate.number = \"\" }\n")

	method := methodNamed(t, file, "Reset")

	assert.Equal(t, "Plate", method.Owner)
	assert.True(t, method.MutatesReceiver)
}

func TestReturnedTypeNamesTheDeclaredTypeIncludingFuncTypes(t *testing.T) {
	source := "package model\n\ntype Plate struct{}\n\ntype Option func(*Plate)\n\nfunc NewPlate() (*Plate, error) { return nil, nil }\n\nfunc WithSeal() Option { return nil }\n\nfunc All() []Plate { return nil }\n\nfunc Plain() string { return \"\" }\n"

	file := extractOne(t, source)

	assert.Equal(t, "Plate", functionNamed(t, file, "NewPlate").ReturnedType)
	assert.Equal(t, "Option", functionNamed(t, file, "WithSeal").ReturnedType)
	assert.Equal(t, "Plate", functionNamed(t, file, "All").ReturnedType)
	assert.Empty(t, functionNamed(t, file, "Plain").ReturnedType)
}
