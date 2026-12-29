package sarif

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMarkSuccessful_InjectsWhenAbsent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.sarif")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"ruff"}},"results":[]}]}`), 0o644))

	require.NoError(t, MarkSuccessful(path))

	run := readRun(t, path)
	inv := run["invocations"].([]any)[0].(map[string]any)
	assert.Equal(t, true, inv["executionSuccessful"])
}

func TestMarkSuccessful_KeepsExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.sarif")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"pmd"}},"results":[],"invocations":[{"executionSuccessful":false}]}]}`), 0o644))

	require.NoError(t, MarkSuccessful(path))

	run := readRun(t, path)
	inv := run["invocations"].([]any)[0].(map[string]any)
	assert.Equal(t, false, inv["executionSuccessful"])
}

func TestWriteFailed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, WriteFailed(path, "ruff", "invalid config"))

	run := readRun(t, path)
	inv := run["invocations"].([]any)[0].(map[string]any)
	assert.Equal(t, false, inv["executionSuccessful"])
	note := inv["toolExecutionNotifications"].([]any)[0].(map[string]any)
	assert.Equal(t, "error", note["level"])
	assert.Contains(t, note["message"].(map[string]any)["text"], "invalid config")
}

func readRun(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(data, &doc))
	return doc["runs"].([]any)[0].(map[string]any)
}

func TestAmend_AppliesTheChangeToEveryRunAndKeepsTheRest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.sarif")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":"2.1.0","extra":1,"runs":[{"tool":{"driver":{"name":"a"}},"results":[]},{"tool":{"driver":{"name":"b"}},"results":[{"ruleId":"R"}]}]}`), 0o644))

	require.NoError(t, Amend(path, func(run map[string]any) {
		run["marked"] = true
	}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var document map[string]any
	require.NoError(t, json.Unmarshal(data, &document))
	assert.Equal(t, float64(1), document["extra"])
	runs := document["runs"].([]any)
	require.Len(t, runs, 2)
	for _, entry := range runs {
		assert.Equal(t, true, entry.(map[string]any)["marked"])
	}
	assert.Len(t, runs[1].(map[string]any)["results"], 1)
}

func TestAmend_FailsOnAMissingFile(t *testing.T) {
	err := Amend(filepath.Join(t.TempDir(), "missing.sarif"), func(map[string]any) {})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "read sarif")
}

func TestAmend_FailsOnInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.sarif")
	require.NoError(t, os.WriteFile(path, []byte("not json"), 0o644))

	err := Amend(path, func(map[string]any) {})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "decode sarif")
}

func TestAmend_FailsWhenThereIsNoRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.sarif")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":"2.1.0","runs":[]}`), 0o644))

	err := Amend(path, func(map[string]any) {})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no run")
}

func TestAmend_FailsWhenTheFileCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.sarif")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":"2.1.0","runs":[{}]}`), 0o644))
	require.NoError(t, os.Chmod(path, 0o444))
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })

	err := Amend(path, func(map[string]any) {})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write sarif")
}

func TestAmend_SkipsRunsThatAreNotObjects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.sarif")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":"2.1.0","runs":[1,{}]}`), 0o644))
	calls := 0

	require.NoError(t, Amend(path, func(map[string]any) { calls++ }))

	assert.Equal(t, 1, calls)
}
