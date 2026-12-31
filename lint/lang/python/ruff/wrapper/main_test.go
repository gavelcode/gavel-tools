package wrapper

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fakeRuffEmit = `#!/bin/sh
for a in "$@"; do case "$a" in --output-file=*) o="${a#--output-file=}";; esac; done
[ -n "$o" ] && printf '{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"ruff"}},"results":[]}]}' > "$o"
`

func writeFakeScript(t *testing.T, exitCode int) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-ruff")
	script := fakeRuffEmit + fmt.Sprintf("exit %d\n", exitCode)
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
	t.Setenv("PATH", t.TempDir())
	toolArgs := []string{"--out", "/tmp/out.sarif", "file.py"}

	code := Main(toolArgs)

	assert.Equal(t, 1, code)
}

func TestExecute_Success(t *testing.T) {
	ruff := writeFakeScript(t, 0)
	out := filepath.Join(t.TempDir(), "out.sarif")
	toolArgs := []string{"--ruff", ruff, "--out", out, "test.py"}

	code := Main(toolArgs)

	assert.Equal(t, 0, code)
}

func TestBuildArgs(t *testing.T) {
	got := buildArgs("/tmp/out.sarif", []string{"foo.py", "bar.py"})

	assert.Equal(t, []string{
		"check",
		"--output-format=sarif",
		"--no-fix",
		"--exit-zero",
		"--output-file=/tmp/out.sarif",
		"foo.py",
		"bar.py",
	}, got)
}

func TestBuildArgsSingleFile(t *testing.T) {
	got := buildArgs("/tmp/out.sarif", []string{"main.py"})

	assert.Len(t, got, 6)
	assert.Equal(t, "main.py", got[5])
}

func TestRun_Success(t *testing.T) {
	ruff := writeFakeScript(t, 0)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run(ruff, out, []string{"test.py"})

	require.NoError(t, err)
	data, readErr := os.ReadFile(out)
	require.NoError(t, readErr)
	assert.Contains(t, string(data), `"executionSuccessful": true`)
}

func TestRun_MkdirAllError(t *testing.T) {
	ruff := writeFakeScript(t, 0)

	err := run(ruff, "/dev/null/impossible/out.sarif", []string{"test.py"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create output dir")
}

func TestRun_RuffNotFound(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run("", out, []string{"test.py"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "ruff not found")
}

func TestRun_RuffFoundInPath(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "ruff")
	require.NoError(t, os.WriteFile(bin, []byte(fakeRuffEmit+"exit 0\n"), 0o755))
	t.Setenv("PATH", tmp)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run("", out, []string{"test.py"})

	require.NoError(t, err)
}

func TestRun_CommandError(t *testing.T) {
	ruff := writeFakeScript(t, 1)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run(ruff, out, []string{"test.py"})

	require.NoError(t, err)
	data, readErr := os.ReadFile(out)
	require.NoError(t, readErr)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestResolveBazelExternal_ExistingPath(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "ruff")
	require.NoError(t, os.WriteFile(bin, []byte("x"), 0o755))

	got := resolveBazelExternal(bin)

	assert.Equal(t, bin, got)
}

func TestResolveBazelExternal_NonExistentPath(t *testing.T) {
	got := resolveBazelExternal("/nonexistent/ruff")

	assert.Equal(t, "/nonexistent/ruff", got)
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

const realRuffSyntaxError = `{"$schema":"https://json.schemastore.org/sarif-2.1.0.json","runs":[{"results":[` +
	`{"level":"error","locations":[{"physicalLocation":{"artifactLocation":{"uri":"file:///ws/svc/bad.py"},"region":{"endColumn":8,"endLine":1,"startColumn":7,"startLine":1}}}],"message":{"text":"Expected a parameter or the end of the parameter list"},"ruleId":"invalid-syntax"},` +
	`{"level":"error","locations":[{"physicalLocation":{"artifactLocation":{"uri":"file:///ws/svc/bad.py"},"region":{"endColumn":1,"endLine":2,"startColumn":8,"startLine":1}}}],"message":{"text":"Expected ` + "`)`" + `, found newline"},"ruleId":"invalid-syntax"},` +
	`{"level":"error","locations":[{"physicalLocation":{"artifactLocation":{"uri":"file:///ws/svc/worse.py"},"region":{"endColumn":2,"endLine":4,"startColumn":1,"startLine":4}}}],"message":{"text":"Expected an expression"},"ruleId":"invalid-syntax"},` +
	`{"level":"error","locations":[{"physicalLocation":{"artifactLocation":{"uri":"file:///ws/svc/ok.py"},"region":{"endColumn":10,"endLine":1,"startColumn":8,"startLine":1}}}],"message":{"text":"` + "`os`" + ` imported but unused"},"ruleId":"F401"}` +
	`],"tool":{"driver":{"name":"ruff"}}}],"version":"2.1.0"}`

const ruffWithoutRuleID = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"ruff"}},"results":[` +
	`{"level":"error","locations":[{"physicalLocation":{"artifactLocation":{"uri":"file:///ws/svc/bad.py"},"region":{"startLine":3}}}],"message":{"text":"Expected an expression"}}` +
	`]}]}`

func writeRuffEmitting(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "emit.sarif")
	require.NoError(t, os.WriteFile(data, []byte(body), 0o644))
	bin := filepath.Join(dir, "fake-ruff")
	script := fmt.Sprintf(`#!/bin/sh
for a in "$@"; do case "$a" in --output-file=*) o="${a#--output-file=}";; esac; done
cp %s "$o"
`, data)
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))
	return bin
}

func runAndRead(t *testing.T, ruff string) map[string]any {
	t.Helper()
	return runOnAndRead(t, ruff, sourceFile(t, "bad.py", "x = 1\n"))
}

func sourceFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func runOnAndRead(t *testing.T, ruff string, files ...string) map[string]any {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.sarif")
	require.NoError(t, run(ruff, out, files))
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	var document map[string]any
	require.NoError(t, json.Unmarshal(data, &document))
	return document["runs"].([]any)[0].(map[string]any)
}

func invocationNotes(t *testing.T, run map[string]any) (bool, []string) {
	t.Helper()
	invocation := run["invocations"].([]any)[0].(map[string]any)
	var texts []string
	notes, _ := invocation["toolExecutionNotifications"].([]any)
	for _, entry := range notes {
		note := entry.(map[string]any)
		texts = append(texts, note["level"].(string)+": "+note["message"].(map[string]any)["text"].(string))
	}
	return invocation["executionSuccessful"].(bool), texts
}

func TestRun_SyntaxErrorsMakeTheRunIncomplete(t *testing.T) {
	run := runAndRead(t, writeRuffEmitting(t, realRuffSyntaxError))

	successful, notes := invocationNotes(t, run)

	assert.True(t, successful)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "warning: ")
	assert.Contains(t, notes[0], "2 file(s)")
	assert.Contains(t, notes[0], "incomplete")
	assert.Contains(t, notes[0], "/ws/svc/bad.py:1")
	assert.Contains(t, notes[0], "Expected a parameter")
	assert.Len(t, run["results"], 4, "the syntax errors stay as findings")
}

func TestRun_NoSyntaxErrorIsASuccessfulRun(t *testing.T) {
	run := runAndRead(t, writeFakeScript(t, 0))

	successful, notes := invocationNotes(t, run)

	assert.True(t, successful)
	assert.Empty(t, notes)
}

func TestRun_AResultWithoutARuleIDGetsOneAndCountsAsSyntaxError(t *testing.T) {
	run := runAndRead(t, writeRuffEmitting(t, ruffWithoutRuleID))

	results := run["results"].([]any)
	require.Len(t, results, 1)
	assert.Equal(t, "invalid-syntax", results[0].(map[string]any)["ruleId"])
	_, notes := invocationNotes(t, run)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "1 file(s)")
}

func TestRun_RealRuffSyntaxErrorIsIncompleteAndEveryResultHasARuleID(t *testing.T) {
	ruff, err := exec.LookPath("ruff")
	if err != nil {
		t.Skip("ruff is not available in this environment")
	}
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.py")
	require.NoError(t, os.WriteFile(bad, []byte("def f(:\n    pass\n"), 0o644))
	out := filepath.Join(dir, "out.sarif")

	require.NoError(t, run(ruff, out, []string{bad}))

	data, readErr := os.ReadFile(out)
	require.NoError(t, readErr)
	var document map[string]any
	require.NoError(t, json.Unmarshal(data, &document))
	runEntry := document["runs"].([]any)[0].(map[string]any)
	for _, result := range runEntry["results"].([]any) {
		assert.NotEmpty(t, result.(map[string]any)["ruleId"])
	}
	_, notes := invocationNotes(t, runEntry)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "1 file(s)")
}

func TestRun_ResultsThatAreOddAreHandledWithoutAPlace(t *testing.T) {
	body := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"ruff"}},"results":[7,` +
		`{"level":"error","message":{"text":"Expected an expression"},"ruleId":"invalid-syntax"}]}]}`

	run := runAndRead(t, writeRuffEmitting(t, body))

	_, notes := invocationNotes(t, run)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "1 file(s)")
	assert.Contains(t, notes[0], ":0: Expected an expression")
}

func TestRun_TheNoteNamesTheWorkspacePathNotTheSandboxOne(t *testing.T) {
	body := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"ruff"}},"results":[` +
		`{"level":"error","locations":[{"physicalLocation":{"artifactLocation":{"uri":"file:///p/sandbox/12/execroot/_main/svc/my%20bad.py"},"region":{"startLine":2}}}],"message":{"text":"Expected an expression"},"ruleId":"invalid-syntax"}]}]}`

	run := runAndRead(t, writeRuffEmitting(t, body))

	_, notes := invocationNotes(t, run)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "First: svc/my bad.py:2: Expected an expression")
	assert.NotContains(t, notes[0], "execroot")
}

func TestRun_ASyntaxErrorWithoutAMessageDoesNotPanic(t *testing.T) {
	body := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"ruff"}},"results":[{"level":"error","ruleId":"invalid-syntax"}]}]}`

	run := runAndRead(t, writeRuffEmitting(t, body))

	_, notes := invocationNotes(t, run)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "1 file(s)")
}

func TestRun_AFileThatIsNotUTF8MakesTheRunIncompleteAlsoWhenRuffReportsNothing(t *testing.T) {
	clean := sourceFile(t, "ok.py", "name = \"café\"\n")
	marked := sourceFile(t, "marked.py", "\xef\xbb\xbfx = 1\n")
	latin := sourceFile(t, "latin.py", "# -*- coding: latin-1 -*-\nname = \"caf\xe9\"\n")
	another := sourceFile(t, "another.py", "\xff\xfex\x00")

	_, whole := invocationNotes(t, runOnAndRead(t, writeFakeScript(t, 0), clean, marked))
	successful, partial := invocationNotes(t, runOnAndRead(t, writeFakeScript(t, 0), clean, latin, marked, another))

	assert.Empty(t, whole)
	assert.True(t, successful)
	require.Len(t, partial, 1)
	assert.Contains(t, partial[0], "warning: 2 file(s) cannot be read as UTF-8")
	assert.Contains(t, partial[0], "incomplete")
	assert.Contains(t, partial[0], "First: "+latin)
}

func TestRun_AFileThatIsNotUTF8AndASyntaxErrorAreBothSaid(t *testing.T) {
	latin := sourceFile(t, "latin.py", "name = \"caf\xe9\"\n")

	_, notes := invocationNotes(t, runOnAndRead(t, writeRuffEmitting(t, realRuffSyntaxError), latin))

	require.Len(t, notes, 2)
	assert.Contains(t, notes[0], "2 file(s) have a syntax error")
	assert.Contains(t, notes[1], "1 file(s) cannot be read as UTF-8")
}

func TestRun_AFileThatCannotBeReadMakesTheRunIncomplete(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.py")

	_, notes := invocationNotes(t, runOnAndRead(t, writeFakeScript(t, 0), missing))

	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "First: "+missing)
}
