package wrapper_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/lang/java/archtest/wrapper"
)

func runInProject(t *testing.T, detectCycles string) map[string]any {
	t.Helper()
	dir := t.TempDir()
	config := "layers:\n  app:\n    - com/shop/app/...\n  infra:\n    - com/shop/infra/...\nrules: []\n" + detectCycles
	require.NoError(t, os.WriteFile(filepath.Join(dir, "arch.yml"), []byte(config), 0o644))
	source := filepath.FromSlash("src/main/java/com/shop/app/A.java")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.Dir(source)), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, source), []byte("package com.shop.app;\n\nimport com.shop.infra.Db;\n\npublic class A {}\n"), 0o644))
	orig, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(orig) })
	out := filepath.Join(dir, "out.sarif")

	code := wrapper.Main([]string{"--config", "arch.yml", "--out", out, source})

	require.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	var document struct {
		Runs []map[string]any `json:"runs"`
	}
	require.NoError(t, json.Unmarshal(data, &document))
	require.Len(t, document.Runs, 1)
	return document.Runs[0]
}

func TestLayerDependencies_AreReportedWhenDetectingCycles(t *testing.T) {
	run := runInProject(t, "detect_cycles: true\n")

	properties, _ := run["properties"].(map[string]any)
	assert.Equal(t, []any{map[string]any{
		"sourceLayer": "app", "targetLayer": "infra",
		"sourcePkg": "src/main/java/com/shop/app", "targetPkg": "com/shop/infra",
		"file": "src/main/java/com/shop/app/A.java", "line": float64(3),
	}}, properties["layerDependencies"])
}

func TestLayerDependencies_AreAbsentWhenNotDetectingCycles(t *testing.T) {
	run := runInProject(t, "")

	assert.NotContains(t, run, "properties")
}
