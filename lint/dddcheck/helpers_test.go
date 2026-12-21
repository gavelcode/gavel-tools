package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func domainConfig() dddcheck.Config {
	return dddcheck.Config{
		Domain: []string{"core/domain/..."},
		Roles: map[dddcheck.Role][]string{
			dddcheck.RoleAggregates:   {"model", "aggregates"},
			dddcheck.RoleValueObjects: {"valueobjects"},
			dddcheck.RoleRepositories: {"repositories"},
			dddcheck.RoleServices:     {"service", "services"},
		},
	}.WithDefaults()
}

func summary(findings []dddcheck.Finding) []string {
	found := []string{}
	for _, finding := range findings {
		found = append(found, finding.Rule+":"+finding.Symbol)
	}
	return found
}

func check(t *testing.T, config dddcheck.Config, files ...dddcheck.File) []string {
	t.Helper()
	return summary(dddcheck.Check(config, files))
}

func fileIn(directory string, edit func(*dddcheck.File)) dddcheck.File {
	file := dddcheck.File{Path: "core/domain/" + directory + "/thing.go"}
	edit(&file)
	return file
}

func structType(name string, fields ...dddcheck.Field) dddcheck.Type {
	return dddcheck.Type{Name: name, Kind: dddcheck.KindStruct, Line: 3, Fields: fields, CarriesData: len(fields) > 0}
}

func requireNone(t *testing.T, config dddcheck.Config, files ...dddcheck.File) {
	t.Helper()
	require.Empty(t, check(t, config, files...))
}
