package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const aggregateDirectory = "core/casefile/domain/aggregates/casefile/"

func aggregateWith(methods ...dddcheck.Method) dddcheck.File {
	return dddcheck.File{Path: aggregateDirectory + "casefile.go", Types: []dddcheck.Type{structType("Casefile",
		dddcheck.Field{Name: "name", Line: 4},
		dddcheck.Field{Name: "fresh", Line: 5},
		dddcheck.Field{Name: "items", Line: 6, Collection: true},
		dddcheck.Field{Name: "labels", Line: 7, Collection: true},
		dddcheck.Field{Name: "owner", Line: 8},
	)}, Methods: methods}
}

func setter(name string, from dddcheck.AssignedFrom) dddcheck.Method {
	return dddcheck.Method{
		Callable: dddcheck.Callable{Name: name, Line: 12}, Owner: "Casefile", Public: true, ReturnsNothing: true,
		Assignments: []dddcheck.Assignment{{Field: "name", Line: 13, From: from}},
	}
}

func TestD15AMethodThatOnlyAssignsAParameterOrAConstantIsASetter(t *testing.T) {
	for _, from := range []dddcheck.AssignedFrom{dddcheck.AssignedFromParameter, dddcheck.AssignedFromConstant} {
		t.Run(string(from), func(t *testing.T) {
			got := check(t, contextConfig(), aggregateWith(setter("MarkFresh", from)))

			assert.Equal(t, []string{"D15-aggregate-setter:Casefile.MarkFresh"}, got)
		})
	}
}

func TestD15SeveralPlainAssignmentsAreStillASetter(t *testing.T) {
	method := setter("Rename", dddcheck.AssignedFromParameter)
	method.Assignments = append(method.Assignments, dddcheck.Assignment{Field: "fresh", Line: 14, From: dddcheck.AssignedFromConstant})

	assert.Equal(t, []string{"D15-aggregate-setter:Casefile.Rename"}, check(t, contextConfig(), aggregateWith(method)))
}

func TestD15BusinessMethodsAreNotSetters(t *testing.T) {
	computed := setter("Archive", dddcheck.AssignedFromOther)
	guarded := setter("Rename", dddcheck.AssignedFromParameter)
	guarded.OtherStatements = 1
	failing := setter("Reopen", dddcheck.AssignedFromParameter)
	failing.ReturnsNothing = false
	private := setter("rename", dddcheck.AssignedFromParameter)
	private.Public = false
	empty := setter("Touch", dddcheck.AssignedFromParameter)
	empty.Assignments = nil
	mixed := setter("Reset", dddcheck.AssignedFromParameter)
	mixed.Assignments = append(mixed.Assignments, dddcheck.Assignment{Field: "items", Line: 14, From: dddcheck.AssignedFromOther})

	requireNone(t, contextConfig(), aggregateWith(computed, guarded, failing, private, empty, mixed))
}

func TestD15OnlyAggregatesAreChecked(t *testing.T) {
	file := dddcheck.File{
		Path:    "core/casefile/domain/valueobjects/money.go",
		Methods: []dddcheck.Method{setter("SetName", dddcheck.AssignedFromParameter)},
	}
	service := dddcheck.File{
		Path:    "core/casefile/domain/services/rename.go",
		Methods: []dddcheck.Method{setter("SetName", dddcheck.AssignedFromParameter)},
	}

	requireNone(t, contextConfig(), file, service)
}

func returning(name string, fields ...string) dddcheck.Method {
	return dddcheck.Method{
		Callable: dddcheck.Callable{Name: name, Line: 20}, Owner: "Casefile", Public: true, ReturnedFields: fields,
	}
}

func TestD17ReturningACollectionFieldAsIsIsReported(t *testing.T) {
	got := check(t, contextConfig(), aggregateWith(returning("Items", "items"), returning("Labels", "labels")))

	assert.Equal(t, []string{"D17-exposed-collection:Casefile.Items", "D17-exposed-collection:Casefile.Labels"}, got)
}

func TestD17ValueObjectsAreCheckedToo(t *testing.T) {
	file := dddcheck.File{
		Path:    "core/casefile/domain/valueobjects/tags.go",
		Types:   []dddcheck.Type{structType("Casefile", dddcheck.Field{Name: "items", Line: 4, Collection: true})},
		Methods: []dddcheck.Method{returning("Items", "items")},
	}

	assert.Equal(t, []string{"D17-exposed-collection:Casefile.Items"}, check(t, contextConfig(), file))
}

func TestD17WhatIsNotAnExposedCollectionIsLeftAlone(t *testing.T) {
	copying := returning("Items")
	private := returning("items", "items")
	private.Public = false
	scalar := returning("Name", "name")
	unknownField := returning("Other", "elsewhere")
	service := dddcheck.File{
		Path:    "core/casefile/domain/services/list.go",
		Types:   []dddcheck.Type{structType("Casefile", dddcheck.Field{Name: "items", Line: 4, Collection: true})},
		Methods: []dddcheck.Method{returning("Items", "items")},
	}
	otherType := returning("Items", "items")
	otherType.Owner = "Evidence"

	requireNone(t, contextConfig(), aggregateWith(copying, private, scalar, unknownField, otherType))
	assert.NotContains(t, check(t, contextConfig(), service), "D17-exposed-collection:Casefile.Items")
}
