package dddcheck_test

import (
	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func contextConfig() dddcheck.Config {
	return dddcheck.Config{
		Domain: []string{"core/**/domain/..."},
		Roles: map[dddcheck.Role][]string{
			dddcheck.RoleAggregates:   {"aggregates"},
			dddcheck.RoleValueObjects: {"valueobjects"},
			dddcheck.RoleRepositories: {"repositories"},
			dddcheck.RoleServices:     {"services"},
		},
		Application:    []string{"core/**/application/..."},
		Infrastructure: []string{"core/**/infrastructure/..."},
		Contexts: []dddcheck.Context{
			{Name: "casefile", Path: "core/casefile/...", Tables: []string{"casefiles", "evidences"}},
			{Name: "iam", Path: "core/iam/...", Tables: []string{"iam_users"}},
		},
		Published:   []string{"core/iam/domain/valueobjects/..."},
		ContextFree: []string{"core/platform/..."},
	}.WithDefaults()
}

func importing(filePath string, paths ...string) dddcheck.File {
	file := dddcheck.File{Path: filePath}
	for position, importPath := range paths {
		file.Imports = append(file.Imports, dddcheck.Import{Path: importPath, Line: position + 3})
	}
	return file
}

func queryingSQL(filePath string, tables ...string) dddcheck.File {
	return dddcheck.File{Path: filePath, SQL: []dddcheck.SQLReference{{Line: 9, Tables: tables}}}
}

func contextOf(name, pattern string) dddcheck.Context {
	return dddcheck.Context{Name: name, Path: pattern}
}

func dddcheckFindings(config dddcheck.Config, files ...dddcheck.File) []dddcheck.Finding {
	return dddcheck.Check(config, files)
}
