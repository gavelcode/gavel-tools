package wrapper

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/resolve"
)

func chdir(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(orig) })
}

func writeConfig(t *testing.T, dir string) string {
	t.Helper()
	configPath := filepath.Join(dir, "architecture.yml")
	require.NoError(t, os.WriteFile(configPath, []byte("layers:\n  domain:\n    - src/domain/...\n  infra:\n    - src/infrastructure/...\nrules:\n  - name: domain-no-infra\n    source: domain\n    deny:\n      - infra\n"), 0o644))
	return configPath
}

func TestExecute_MissingConfig(t *testing.T) {
	toolArgs := []string{"--out", "/tmp/out.sarif", "file.rs"}

	code := Main(toolArgs)

	assert.Equal(t, 2, code)
}

func TestExecute_MissingOut(t *testing.T) {
	toolArgs := []string{"--config", "/tmp/arch.yml", "file.rs"}

	code := Main(toolArgs)

	assert.Equal(t, 2, code)
}

func TestExecute_MissingFiles(t *testing.T) {
	toolArgs := []string{"--config", "/tmp/arch.yml", "--out", "/tmp/out.sarif"}

	code := Main(toolArgs)

	assert.Equal(t, 2, code)
}

func TestExecute_RunError(t *testing.T) {
	dir := t.TempDir()
	toolArgs := []string{"--config", "/nonexistent/arch.yml", "--out", filepath.Join(dir, "out.sarif"), "file.rs"}

	code := Main(toolArgs)

	assert.Equal(t, 1, code)
}

func TestExecute_Success(t *testing.T) {
	dir := t.TempDir()
	configPath := writeConfig(t, dir)
	srcDir := filepath.Join(dir, "src", "domain")
	require.NoError(t, os.MkdirAll(srcDir, 0o755))
	srcFile := filepath.Join(srcDir, "test.rs")
	require.NoError(t, os.WriteFile(srcFile, []byte("fn main() {}\n"), 0o644))
	outPath := filepath.Join(dir, "out", "result.sarif")
	toolArgs := []string{"--config", configPath, "--out", outPath, srcFile}

	code := Main(toolArgs)

	assert.Equal(t, 0, code)
}

func TestRun_FullFlow(t *testing.T) {
	dir := t.TempDir()
	configPath := writeConfig(t, dir)
	srcDir := filepath.Join(dir, "src", "domain", "order")
	require.NoError(t, os.MkdirAll(srcDir, 0o755))
	srcFile := filepath.Join(srcDir, "order.rs")
	require.NoError(t, os.WriteFile(srcFile, []byte("fn main() {}\n"), 0o644))
	outPath := filepath.Join(dir, "out", "results.sarif")

	err := run(configPath, outPath, []string{srcFile}, resolve.Config{})

	require.NoError(t, err)
	_, statErr := os.Stat(outPath)
	assert.NoError(t, statErr)
}

func TestRun_MkdirAllError(t *testing.T) {
	dir := t.TempDir()
	configPath := writeConfig(t, dir)

	err := run(configPath, "/dev/null/impossible/out.sarif", []string{"file.rs"}, resolve.Config{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create output dir")
}

func TestRun_LoadConfigError(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out", "result.sarif")

	err := run("/nonexistent/arch.yml", outPath, []string{"file.rs"}, resolve.Config{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
}

func TestRun_EvaluateFileError(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	configPath := writeConfig(t, dir)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "src", "domain"), 0o755))
	outPath := filepath.Join(dir, "out", "result.sarif")

	err := run(configPath, outPath, []string{"src/domain/nonexistent.rs"}, resolve.Config{})

	require.NoError(t, err)
	data, readErr := os.ReadFile(outPath)
	require.NoError(t, readErr)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestRun_WriteSARIFError(t *testing.T) {
	dir := t.TempDir()
	configPath := writeConfig(t, dir)
	srcDir := filepath.Join(dir, "src", "domain")
	require.NoError(t, os.MkdirAll(srcDir, 0o755))
	srcFile := filepath.Join(srcDir, "test.rs")
	require.NoError(t, os.WriteFile(srcFile, []byte("fn main() {}\n"), 0o644))
	outDir := filepath.Join(dir, "out")
	require.NoError(t, os.MkdirAll(outDir, 0o755))
	require.NoError(t, os.Chmod(outDir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(outDir, 0o755) })

	err := run(configPath, filepath.Join(outDir, "result.sarif"), []string{srcFile}, resolve.Config{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write sarif")
}

func TestCrateFlag_Set(t *testing.T) {
	flags := crateFlag{}

	require.NoError(t, flags.Set("my_crate=core/my/pkg/src"))

	assert.Equal(t, "core/my/pkg/src", flags["my_crate"])
	assert.Contains(t, flags.String(), "my_crate=core/my/pkg/src")
	require.Error(t, flags.Set("novalue"))
	require.Error(t, flags.Set("=pkg"))
}
