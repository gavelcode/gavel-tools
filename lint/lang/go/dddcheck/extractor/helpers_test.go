package extractor_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
	"github.com/gavelcode/gavel-tools/lint/lang/go/dddcheck/extractor"
)

func extractOne(t *testing.T, source string) dddcheck.File {
	t.Helper()
	files := extractAll(t, extractor.Source{Path: "core/domain/model/thing.go", Content: []byte(source)})
	require.Len(t, files, 1)
	return files[0]
}

func extractAll(t *testing.T, sources ...extractor.Source) []dddcheck.File {
	t.Helper()
	files, failures := extractor.Extract("", sources)
	require.Empty(t, failures)
	return files
}

func typeNamed(t *testing.T, file dddcheck.File, name string) dddcheck.Type {
	t.Helper()
	for _, declared := range file.Types {
		if declared.Name == name {
			return declared
		}
	}
	require.FailNow(t, "type not extracted: "+name)
	return dddcheck.Type{}
}

func methodNamed(t *testing.T, file dddcheck.File, name string) dddcheck.Method {
	t.Helper()
	for _, method := range file.Methods {
		if method.Name == name {
			return method
		}
	}
	require.FailNow(t, "method not extracted: "+name)
	return dddcheck.Method{}
}

func functionNamed(t *testing.T, file dddcheck.File, name string) dddcheck.Function {
	t.Helper()
	for _, function := range file.Functions {
		if function.Name == name {
			return function
		}
	}
	require.FailNow(t, "function not extracted: "+name)
	return dddcheck.Function{}
}

const moduleName = "example.test/app"

func extractIn(t *testing.T, filePath, source string) dddcheck.File {
	t.Helper()
	files, failures := extractor.Extract(moduleName, []extractor.Source{{Path: filePath, Content: []byte(source)}})
	require.Empty(t, failures)
	require.Len(t, files, 1)
	return files[0]
}

func extractPackage(t *testing.T, sources ...extractor.Source) []dddcheck.File {
	t.Helper()
	files, failures := extractor.Extract(moduleName, sources)
	require.Empty(t, failures)
	return files
}

func fieldNamed(t *testing.T, declared dddcheck.Type, name string) dddcheck.Field {
	t.Helper()
	for _, field := range declared.Fields {
		if field.Name == name {
			return field
		}
	}
	require.FailNow(t, "field not extracted: "+name)
	return dddcheck.Field{}
}
