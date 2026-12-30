package wrapper

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	problemCount    = 60
	linterHeader    = "version: \"2\"\nlinters:\n  default: none\n  enable: [%s]\n"
	fixtureGoMod    = "module example.com/limit\n\ngo 1.22\n"
	fixtureFileMode = 0o644
)

func unusedFunctions() string {
	var source strings.Builder
	source.WriteString("package p\n\n")
	for index := range problemCount {
		fmt.Fprintf(&source, "func unused%d() {}\n\n", index)
	}
	return source.String()
}

func uncheckedCalls() string {
	var source strings.Builder
	source.WriteString("package p\n\nimport \"os\"\n\n")
	for index := range problemCount {
		fmt.Fprintf(&source, "func Run%d() {\n\tos.Remove(\"file\")\n}\n\n", index)
	}
	return source.String()
}

func runRealGolangci(t *testing.T, source, linter, configTail string) int {
	t.Helper()
	workDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workDir, "go.mod"), []byte(fixtureGoMod), fixtureFileMode))
	require.NoError(t, os.Mkdir(filepath.Join(workDir, "p"), dirPermission))
	require.NoError(t, os.WriteFile(filepath.Join(workDir, "p", "p.go"), []byte(source), fixtureFileMode))
	config := fmt.Sprintf(linterHeader, linter) + configTail
	require.NoError(t, os.WriteFile(filepath.Join(workDir, configFileName), []byte(config), fixtureFileMode))
	outputPath := filepath.Join(workDir, "out.sarif")
	cmd := exec.Command(absoluteFromEnv(t, "GAVEL_TEST_GOLANGCI_LINT"), buildLintArgs("./p", outputPath, false, "--config="+configFileName)...)
	cmd.Dir = workDir
	scratch := t.TempDir()
	cmd.Env = []string{
		"PATH=" + goBinDir(t) + ":/usr/bin:/bin",
		"HOME=" + scratch,
		"GOCACHE=" + filepath.Join(scratch, "build"),
		"GOLANGCI_LINT_CACHE=" + filepath.Join(scratch, "lint"),
		"GOPROXY=off",
		"GOTOOLCHAIN=local",
		"GOFLAGS=-mod=mod",
	}
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
	data, err := os.ReadFile(outputPath)
	require.NoError(t, err)
	var document struct {
		Runs []struct {
			Results []json.RawMessage `json:"results"`
		} `json:"runs"`
	}
	require.NoError(t, json.Unmarshal(data, &document))
	require.Len(t, document.Runs, 1)
	return len(document.Runs[0].Results)
}

func absoluteFromEnv(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	require.NotEmpty(t, value, "%s is set by the BUILD file", name)
	return filepath.Join(os.Getenv("TEST_SRCDIR"), value)
}

func goBinDir(t *testing.T) string {
	t.Helper()
	anchor := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(anchor, "go.mod"), []byte(fixtureGoMod), fixtureFileMode))
	cmd := exec.Command(absoluteFromEnv(t, "GAVEL_TEST_GO"), "env", "GOROOT")
	cmd.Dir = anchor
	cmd.Env = []string{"RUNFILES_DIR=" + os.Getenv("TEST_SRCDIR"), "BUILD_WORKSPACE_DIRECTORY=" + anchor}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	return filepath.Join(strings.TrimSpace(string(output)), "bin")
}

func TestRealGolangci_ReportsEverySixtyProblemsWhateverTheConfigurationSays(t *testing.T) {
	configurations := map[string]string{
		"says nothing":  "",
		"says 50 and 3": "issues:\n  max-issues-per-linter: 50\n  max-same-issues: 3\n",
		"says 0":        "issues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\n",
		"says 7 and 1":  "issues:\n  max-issues-per-linter: 7\n  max-same-issues: 1\n",
	}
	sources := map[string]struct{ linter, source string }{
		"different texts": {"unused", unusedFunctions()},
		"the same text":   {"errcheck", uncheckedCalls()},
	}
	for sourceName, fixture := range sources {
		for configName, configTail := range configurations {
			t.Run(sourceName+" when the configuration "+configName, func(t *testing.T) {
				assert.Equal(t, problemCount, runRealGolangci(t, fixture.source, fixture.linter, configTail))
			})
		}
	}
}
