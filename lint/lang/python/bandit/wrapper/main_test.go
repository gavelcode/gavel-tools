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

const fakeBanditEmit = `#!/bin/sh
prev=""
for a in "$@"; do [ "$prev" = "--output" ] && o="$a"; prev="$a"; done
[ -n "$o" ] && printf '{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"bandit"}},"results":[]}]}' > "$o"
`

func writeFakeScript(t *testing.T, exitCode int) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-python")
	script := fakeBanditEmit + fmt.Sprintf("exit %d\n", exitCode)
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))
	return bin
}

func TestExecute_MissingOut(t *testing.T) {
	toolArgs := []string{"file.py"}

	code := Main(toolArgs)

	assert.Equal(t, 2, code)
}

func TestExecute_MissingFiles(t *testing.T) {
	toolArgs := []string{"--out", "/tmp/out.sarif"}

	code := Main(toolArgs)

	assert.Equal(t, 2, code)
}

func TestExecute_RunError(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.sarif")
	toolArgs := []string{"--python", "/nonexistent/python3", "--out", out, "file.py"}

	code := Main(toolArgs)

	assert.Equal(t, 0, code)
	data, _ := os.ReadFile(out)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestExecute_SuccessWithExplicitPython(t *testing.T) {
	fakePython := writeFakeScript(t, 0)
	out := filepath.Join(t.TempDir(), "out.sarif")
	toolArgs := []string{"--python", fakePython, "--out", out, "test.py"}

	code := Main(toolArgs)

	assert.Equal(t, 0, code)
}

func TestBuildArgs(t *testing.T) {
	got := buildArgs("/tmp/out.sarif", []string{"foo.py", "bar.py"})

	assert.Equal(t, []string{
		"-m", "bandit",
		"--format", "sarif",
		"--exit-zero",
		"--output", "/tmp/out.sarif",
		"foo.py",
		"bar.py",
	}, got)
}

func TestBuildEnvWithSitePackages(t *testing.T) {
	t.Setenv("PYTHONPATH", "/old/path")

	got := buildEnv("/path/to/site-packages")

	foundNew := false
	foundOld := false
	for _, item := range got {
		if item == "PYTHONPATH=/path/to/site-packages" {
			foundNew = true
		}
		if item == "PYTHONPATH=/old/path" {
			foundOld = true
		}
	}
	assert.True(t, foundNew, "new PYTHONPATH should be set")
	assert.False(t, foundOld, "old PYTHONPATH should be filtered")
}

func TestBuildEnvWithoutSitePackages(t *testing.T) {
	got := buildEnv("")

	for _, item := range got {
		assert.False(t, len(item) > 11 && item[:11] == "PYTHONPATH=", "PYTHONPATH should not be added")
	}
}

func TestFindPython_ReturnsNonEmpty(t *testing.T) {
	python, err := findPython()
	if err != nil {
		t.Skip("python3 not available in this environment")
	}

	assert.NotEmpty(t, python)
}

func TestFindPython_FallbackCandidate(t *testing.T) {
	emptyDir := t.TempDir()
	t.Setenv("PATH", emptyDir)

	python, err := findPython()
	if err != nil {
		t.Skip("no hardcoded python3 candidate exists on this machine")
	}

	assert.NotEmpty(t, python)
}

func TestRun_SuccessWithExplicitPython(t *testing.T) {
	fakePython := writeFakeScript(t, 0)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run(fakePython, "", out, []string{"test.py"})

	require.NoError(t, err)
}

func TestRun_SuccessWithSitePackages(t *testing.T) {
	fakePython := writeFakeScript(t, 0)
	siteDir := t.TempDir()
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run(fakePython, siteDir, out, []string{"test.py"})

	require.NoError(t, err)
}

func TestRun_MkdirAllError(t *testing.T) {
	fakePython := writeFakeScript(t, 0)

	err := run(fakePython, "", "/dev/null/impossible/out.sarif", []string{"test.py"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create output dir")
}

func TestRun_FindPythonFallback(t *testing.T) {
	emptyDir := t.TempDir()
	t.Setenv("PATH", emptyDir)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run("", "", out, []string{"test.py"})

	if err == nil {
		t.Skip("hardcoded python3 candidate exists, cannot test not-found path")
	}
	assert.True(t, strings.Contains(err.Error(), "python3 not found") || strings.Contains(err.Error(), "bandit"))
}

func TestRun_CommandError(t *testing.T) {
	fakePython := writeFakeScript(t, 1)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run(fakePython, "", out, []string{"test.py"})

	require.NoError(t, err)
	data, readErr := os.ReadFile(out)
	require.NoError(t, readErr)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestResolveBazelExternal_ExistingPath(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "python3")
	require.NoError(t, os.WriteFile(bin, []byte("x"), 0o755))

	got := resolveBazelExternal(bin)

	assert.Equal(t, bin, got)
}

func TestResolveBazelExternal_NonExistentPath(t *testing.T) {
	got := resolveBazelExternal("/nonexistent/python3")

	assert.Equal(t, "/nonexistent/python3", got)
}

func TestResolveBazelExternal_ExternalPrefixAlternate(t *testing.T) {
	tmp := t.TempDir()
	workDir := filepath.Join(tmp, "a", "b")
	require.NoError(t, os.MkdirAll(workDir, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(tmp, "external", "foo"), 0o755))
	origDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(workDir))
	t.Cleanup(func() { _ = os.Chdir(origDir) })

	got := resolveBazelExternal("external/foo")

	assert.Equal(t, filepath.Join("..", "..", "external", "foo"), got)
}

func TestResolveBazelExternal_ExternalPrefixGlobMatch(t *testing.T) {
	tmp := t.TempDir()
	workDir := filepath.Join(tmp, "a", "b")
	require.NoError(t, os.MkdirAll(workDir, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(tmp, "external", "prefix~foo"), 0o755))
	origDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(workDir))
	t.Cleanup(func() { _ = os.Chdir(origDir) })

	got := resolveBazelExternal("external/foo")

	assert.Equal(t, filepath.Join("..", "..", "external", "prefix~foo"), got)
}

func TestResolveBazelExternal_ExternalPrefixNoMatch(t *testing.T) {
	tmp := t.TempDir()
	workDir := filepath.Join(tmp, "a", "b")
	require.NoError(t, os.MkdirAll(workDir, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(tmp, "external"), 0o755))
	origDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(workDir))
	t.Cleanup(func() { _ = os.Chdir(origDir) })

	got := resolveBazelExternal("external/nomatch")

	assert.Equal(t, "external/nomatch", got)
}

const realBanditSkippedFile = `{"$schema":"https://raw.githubusercontent.com/oasis-tcs/sarif-spec/master/Schemata/sarif-schema-2.1.0.json","version":"2.1.0","runs":[{"tool":{"driver":{"name":"Bandit","version":"1.9.4"}},"invocations":[{"executionSuccessful":true,"endTimeUtc":"2026-12-29T06:28:27Z","toolConfigurationNotifications":[` +
	`{"message":{"text":"syntax error while parsing AST from file"},"level":"error","locations":[{"physicalLocation":{"artifactLocation":{"uri":"svc/bad.py"}}}]},` +
	`{"message":{"text":"syntax error while parsing AST from file"},"level":"error","locations":[{"physicalLocation":{"artifactLocation":{"uri":"svc/worse.py"}}}]}` +
	`]}],"results":[{"ruleId":"B602","level":"error","message":{"text":"subprocess call with shell=True"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"svc/sec.py"},"region":{"startLine":2}}}]}]}]}`

func writeBanditEmitting(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "emit.sarif")
	require.NoError(t, os.WriteFile(data, []byte(body), 0o644))
	bin := filepath.Join(dir, "fake-python")
	script := fmt.Sprintf(`#!/bin/sh
prev=""
for a in "$@"; do [ "$prev" = "--output" ] && o="$a"; prev="$a"; done
cp %s "$o"
`, data)
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))
	return bin
}

func readInvocation(t *testing.T, path string) (map[string]any, []any) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var document map[string]any
	require.NoError(t, json.Unmarshal(data, &document))
	run := document["runs"].([]any)[0].(map[string]any)
	return run["invocations"].([]any)[0].(map[string]any), run["results"].([]any)
}

func TestRun_FilesBanditSkippedMakeTheRunIncomplete(t *testing.T) {
	python := writeBanditEmitting(t, realBanditSkippedFile)
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(python, "", out, []string{"svc/bad.py"}))

	invocation, results := readInvocation(t, out)
	assert.Len(t, results, 1)
	assert.Equal(t, true, invocation["executionSuccessful"])
	notes := invocation["toolExecutionNotifications"].([]any)
	require.Len(t, notes, 1)
	note := notes[0].(map[string]any)
	assert.Equal(t, "warning", note["level"])
	text := note["message"].(map[string]any)["text"].(string)
	assert.Contains(t, text, "2 file(s)")
	assert.Contains(t, text, "incomplete")
	assert.Contains(t, text, "svc/bad.py")
	assert.Contains(t, text, "syntax error while parsing AST")
	assert.NotNil(t, invocation["endTimeUtc"], "what bandit wrote stays")
}

func TestRun_NothingSkippedIsASuccessfulRun(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(writeFakeScript(t, 0), "", out, []string{"a.py"}))

	invocation, _ := readInvocation(t, out)
	assert.Equal(t, true, invocation["executionSuccessful"])
	assert.Nil(t, invocation["toolExecutionNotifications"])
}

func TestRun_RealBanditWithASyntaxErrorIsIncomplete(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not available in this environment")
	}
	if exec.Command(python, "-c", "import bandit, sarif_om").Run() != nil {
		t.Skip("bandit with the sarif extra is not installed in this environment")
	}
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.py")
	require.NoError(t, os.WriteFile(bad, []byte("def f(:\n    pass\n"), 0o644))
	out := filepath.Join(dir, "out.sarif")

	require.NoError(t, run(python, "", out, []string{bad}))

	invocation, _ := readInvocation(t, out)
	notes := invocation["toolExecutionNotifications"].([]any)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0].(map[string]any)["message"].(map[string]any)["text"], "bad.py")
}

const banditNotificationsWithoutPlaceOrWithInfoLevel = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"Bandit"}},"invocations":[{"executionSuccessful":true,"toolConfigurationNotifications":[` +
	`{"message":{"text":"something odd"},"level":"warning"},` +
	`{"message":{"text":"just so you know"},"level":"note","locations":[{"physicalLocation":{"artifactLocation":{"uri":"svc/a.py"}}}]}` +
	`]}],"results":[]}]}`

func TestRun_ANotificationWithoutAPlaceStillCountsAndANoteDoesNot(t *testing.T) {
	python := writeBanditEmitting(t, banditNotificationsWithoutPlaceOrWithInfoLevel)
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(python, "", out, []string{"svc/a.py"}))

	invocation, _ := readInvocation(t, out)
	notes := invocation["toolExecutionNotifications"].([]any)
	require.Len(t, notes, 1)
	text := notes[0].(map[string]any)["message"].(map[string]any)["text"].(string)
	assert.Contains(t, text, "1 file(s)")
	assert.Contains(t, text, "unknown file: something odd")
}

func TestRun_AReportWithoutARunIsAnError(t *testing.T) {
	python := writeBanditEmitting(t, `{"version":"2.1.0","runs":[]}`)
	out := filepath.Join(t.TempDir(), "out.sarif")

	err := run(python, "", out, []string{"a.py"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no run")
}

func TestRun_TheNoteNamesTheWorkspacePathNotTheSandboxOne(t *testing.T) {
	body := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"Bandit"}},"results":[],"invocations":[{"executionSuccessful":true,"toolConfigurationNotifications":[` +
		`{"message":{"text":"syntax error while parsing AST from file"},"level":"error","locations":[{"physicalLocation":{"artifactLocation":{"uri":"/p/sandbox/12/execroot/_main/svc/bad.py"}}}]}]}]}]}`
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(writeBanditEmitting(t, body), "", out, []string{"svc/bad.py"}))

	invocation, _ := readInvocation(t, out)
	text := invocation["toolExecutionNotifications"].([]any)[0].(map[string]any)["message"].(map[string]any)["text"].(string)
	assert.Contains(t, text, "First: svc/bad.py: syntax error")
	assert.NotContains(t, text, "execroot")
}
