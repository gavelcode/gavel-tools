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

func TestMainRejectsAnUnknownFlag(t *testing.T) {
	assert.Equal(t, 2, wrapper.Main([]string{"--bogus", "a.go"}))
}

func TestMainFailsWhenTheOutputDirectoryCannotBeCreated(t *testing.T) {
	dir := t.TempDir()
	source := write(t, dir, "a.go", "package a\n")
	blocker := write(t, dir, "blocker", "x")

	assert.Equal(t, 1, wrapper.Main([]string{"--out", filepath.Join(blocker, "out.sarif"), source}))
}

func TestMainFailsWhenTheOutputPathIsADirectory(t *testing.T) {
	dir := t.TempDir()
	source := write(t, dir, "a.go", "package a\n")

	assert.Equal(t, 1, wrapper.Main([]string{"--out", dir, source}))
}

func TestMainReportsUnclassifiedFilesAndKeepsGoingPastUnreadableOnes(t *testing.T) {
	dir := t.TempDir()
	unknown := write(t, dir, "notes.txt", "hello\n")
	missing := filepath.Join(dir, "missing.go")
	out := filepath.Join(dir, "out.sarif")

	assert.Equal(t, 0, wrapper.Main([]string{"--out", out, missing, unknown}))
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), "nocomments/unclassified")
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestMainSaysWhenACheckedSourceFileIsNotValidUTF8(t *testing.T) {
	dir := t.TempDir()
	latin := write(t, dir, "legacy.go", "package a\n// caf\xe9\n")
	fine := write(t, dir, "fine.go", "package a\n// note\n")
	out := filepath.Join(dir, "out.sarif")

	assert.Equal(t, 0, wrapper.Main([]string{"--out", out, latin, fine}))

	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"executionSuccessful": true`)
	assert.Contains(t, string(data), `"level": "warning"`)
	assert.Contains(t, string(data), "1 file(s)")
	assert.Contains(t, string(data), "not valid UTF-8")
	assert.Contains(t, string(data), "incomplete")
	assert.Contains(t, string(data), "legacy.go")
	assert.Contains(t, string(data), "nocomments/comment", "the readable file is still checked")
}

func TestMainDoesNotWarnAboutBinaryFilesItNeverChecks(t *testing.T) {
	dir := t.TempDir()
	source := write(t, dir, "a.png", "\x89PNG\x00\x01\xff")
	out := filepath.Join(dir, "out.sarif")

	assert.Equal(t, 0, wrapper.Main([]string{"--out", out, source}))
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "toolExecutionNotifications")
}
