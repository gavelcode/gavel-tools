package wrapper_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/nocomments/wrapper"
)

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func TestMainWritesSARIFWithFindingsAndSucceeds(t *testing.T) {
	dir := t.TempDir()
	source := write(t, dir, "a.go", "package a\n// note\n")
	out := filepath.Join(dir, "nested", "out.sarif")

	code := wrapper.Main([]string{"--out", out, source})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), "nocomments/comment")
	assert.Contains(t, string(data), `"executionSuccessful": true`)
}

func TestMainWritesEmptyResultsForACleanFile(t *testing.T) {
	dir := t.TempDir()
	source := write(t, dir, "a.go", "package a\n")
	out := filepath.Join(dir, "out.sarif")

	assert.Equal(t, 0, wrapper.Main([]string{"--out", out, source}))
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"results": []`)
}

func TestMainReportsAnUnreadableFileAsAFailedInvocation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.sarif")

	code := wrapper.Main([]string{"--out", out, filepath.Join(dir, "missing.go")})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
	assert.Contains(t, string(data), "missing.go")
}

func TestMainSkipsFilesThatAreNotTextLikeTheRustTool(t *testing.T) {
	dir := t.TempDir()
	source := write(t, dir, "a.png", "\x89PNG\x00\x01\xff")
	out := filepath.Join(dir, "out.sarif")

	assert.Equal(t, 0, wrapper.Main([]string{"--out", out, source}))
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"results": []`)
}

func TestMainRequiresOut(t *testing.T) {
	assert.Equal(t, 2, wrapper.Main([]string{"a.go"}))
}

func TestMainRequiresFiles(t *testing.T) {
	assert.Equal(t, 2, wrapper.Main([]string{"--out", filepath.Join(t.TempDir(), "o.sarif")}))
}
