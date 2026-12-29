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

const fakePmdEmit = `#!/bin/sh
for a in "$@"; do case "$a" in --report-file=*) o="${a#--report-file=}";; esac; done
[ -n "$o" ] && printf '{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"PMD"}},"results":[]}]}' > "$o"
`

func writeFakeScript(t *testing.T, exitCode int) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-pmd")
	script := fakePmdEmit + fmt.Sprintf("exit %d\n", exitCode)
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))
	return bin
}

func TestExecute_MissingOut(t *testing.T) {
	toolArgs := []string{"file.java"}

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
	toolArgs := []string{"--out", "/tmp/out.sarif", "file.java"}

	code := Main(toolArgs)

	assert.Equal(t, 1, code)
}

func TestExecute_Success(t *testing.T) {
	pmd := writeFakeScript(t, 0)
	out := filepath.Join(t.TempDir(), "out.sarif")
	toolArgs := []string{"--pmd", pmd, "--out", out, "Test.java"}

	code := Main(toolArgs)

	assert.Equal(t, 0, code)
}

func TestRun_MkdirAllError(t *testing.T) {
	pmd := writeFakeScript(t, 0)

	err := run(pmd, "/dev/null/impossible/out.sarif", []string{"Test.java"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create output dir")
}

func TestRun_PmdNotFound(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run("", out, []string{"Test.java"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "pmd not found")
}

func TestRun_PmdFoundInPath(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "pmd")
	require.NoError(t, os.WriteFile(bin, []byte(fakePmdEmit+"exit 0\n"), 0o755))
	t.Setenv("PATH", tmp)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run("", out, []string{"Test.java"})

	require.NoError(t, err)
}

func TestRun_CommandError(t *testing.T) {
	pmd := writeFakeScript(t, 1)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run(pmd, out, []string{"Test.java"})

	require.NoError(t, err)
	data, readErr := os.ReadFile(out)
	require.NoError(t, readErr)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestWriteFileList_CreatesFileWithPaths(t *testing.T) {
	files := []string{"/src/Foo.java", "/src/Bar.java"}

	path, err := writeFileList(files)
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Remove(path) })

	body, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Contains(t, string(body), "/src/Foo.java\n")
	assert.Contains(t, string(body), "/src/Bar.java\n")
}

func TestWriteFileList_SingleFile(t *testing.T) {
	files := []string{"/src/Main.java"}

	path, err := writeFileList(files)
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Remove(path) })

	body, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, "/src/Main.java\n", string(body))
}

func TestWriteFileList_CreateError(t *testing.T) {
	t.Setenv("TMPDIR", "/dev/null/impossible")

	_, err := writeFileList([]string{"a.java"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create file list")
}

func TestCommandEnv_WithJAVA_HOME(t *testing.T) {
	t.Setenv("JAVA_HOME", "/usr/lib/jvm/java-17")

	got := commandEnv()

	found := false
	for _, item := range got {
		if item == "JAVA_HOME=/usr/lib/jvm/java-17" {
			found = true
		}
	}
	assert.True(t, found, "JAVA_HOME should be present")
}

func TestCommandEnv_WithoutJAVA_HOME(t *testing.T) {
	t.Setenv("JAVA_HOME", "")

	got := commandEnv()

	for _, item := range got {
		assert.False(t, len(item) > 10 && item[:10] == "JAVA_HOME=", "JAVA_HOME should not be present")
	}
}

func TestSanitizedEnv_FiltersJAVA_HOME(t *testing.T) {
	t.Setenv("JAVA_HOME", "/some/path")

	got := sanitizedEnv()

	for _, item := range got {
		assert.False(t, len(item) > 10 && item[:10] == "JAVA_HOME=", "JAVA_HOME should be filtered out")
	}
}

func TestLookupEnv_Found(t *testing.T) {
	env := []string{"HOME=/home/user", "JAVA_HOME=/usr/lib/jvm/java-17"}

	val, ok := lookupEnv(env, "JAVA_HOME")

	assert.True(t, ok)
	assert.Equal(t, "/usr/lib/jvm/java-17", val)
}

func TestLookupEnv_NotFound(t *testing.T) {
	env := []string{"HOME=/home/user", "PATH=/usr/bin"}

	val, ok := lookupEnv(env, "JAVA_HOME")

	assert.False(t, ok)
	assert.Equal(t, "", val)
}

func TestLookupEnv_EmptySlice(t *testing.T) {
	_, ok := lookupEnv([]string{}, "JAVA_HOME")

	assert.False(t, ok)
}

func TestLookupEnv_EmptyValue(t *testing.T) {
	env := []string{"JAVA_HOME="}

	val, ok := lookupEnv(env, "JAVA_HOME")

	assert.True(t, ok)
	assert.Equal(t, "", val)
}

func TestResolveBazelExternal_ExistingPath(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "pmd")
	require.NoError(t, os.WriteFile(bin, []byte("x"), 0o755))

	got := resolveBazelExternal(bin)

	assert.Equal(t, bin, got)
}

func TestResolveBazelExternal_NonExistentPath(t *testing.T) {
	got := resolveBazelExternal("/nonexistent/pmd")

	assert.Equal(t, "/nonexistent/pmd", got)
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

func TestWriteRuleset_ExcludesLoosePackageCoupling(t *testing.T) {
	path, err := writeRuleset(t.TempDir())
	require.NoError(t, err)

	body, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Contains(t, string(body), "LoosePackageCoupling")
	assert.Contains(t, string(body), "category/java/design.xml")
}

func TestWriteRuleset_WriteError(t *testing.T) {
	_, err := writeRuleset(filepath.Join(t.TempDir(), "missing"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write ruleset")
}

func TestRun_RulesetWriteError(t *testing.T) {
	pmd := writeFakeScript(t, 0)
	roDir := t.TempDir()
	require.NoError(t, os.Chmod(roDir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(roDir, 0o755) })

	err := run(pmd, filepath.Join(roDir, "out.sarif"), []string{"Test.java"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write ruleset")
}

func TestResolveRuleset_PrefersProjectRuleset(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, projectRulesetName)
	require.NoError(t, os.WriteFile(project, []byte("<ruleset/>"), 0o644))
	t.Chdir(dir)

	path, cleanup, err := resolveRuleset(t.TempDir())

	require.NoError(t, err)
	assert.Equal(t, projectRulesetName, path)
	assert.False(t, cleanup)
}

func TestResolveRuleset_FallsBackToEmbedded(t *testing.T) {
	t.Chdir(t.TempDir())
	outDir := t.TempDir()

	path, cleanup, err := resolveRuleset(outDir)

	require.NoError(t, err)
	assert.True(t, cleanup)
	body, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Contains(t, string(body), "category/java/design.xml")
}

func TestRun_UsesProjectRuleset(t *testing.T) {
	pmd := writeFakeScript(t, 0)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, projectRulesetName), []byte("<ruleset/>"), 0o644))
	t.Chdir(dir)
	out := filepath.Join(t.TempDir(), "out.sarif")

	err := run(pmd, out, []string{"Test.java"})

	require.NoError(t, err)
	_, statErr := os.Stat(filepath.Join(dir, projectRulesetName))
	assert.NoError(t, statErr, "the project ruleset must not be deleted after the run")
}

const realPmdParseError = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"PMD"}},"results":[` +
	`{"ruleId":"UnusedLocalVariable","level":"warning","message":{"text":"Avoid unused local variables such as 'x'."},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file:///ws/svc/Ok.java"},"region":{"startLine":1}}}]}` +
	`],"invocations":[{"executionSuccessful":false,"toolConfigurationNotifications":[],"toolExecutionNotifications":[` +
	`{"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file:///ws/svc/Bad.java"}}}],"message":{"text":"ParseException: Parse exception in file '/ws/svc/Bad.java' at line 1, column 28: Encountered \"{\".\nWas expecting:\n    \")\" ..."},"exception":{"message":"net.sourceforge.pmd.lang.ast.ParseException: Parse exception"}},` +
	`{"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file:///ws/svc/Worse.java"}}}],"message":{"text":"ParseException: Parse exception in file '/ws/svc/Worse.java' at line 3, column 1: nope"},"exception":{"message":"x"}}` +
	`]}]}]}`

func writePmdExiting(t *testing.T, exitCode int, body string) string {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "emit.sarif")
	require.NoError(t, os.WriteFile(data, []byte(body), 0o644))
	bin := filepath.Join(dir, "fake-pmd")
	script := fmt.Sprintf(`#!/bin/sh
for a in "$@"; do case "$a" in --report-file=*) o="${a#--report-file=}";; esac; done
cp %s "$o"
exit %d
`, data, exitCode)
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))
	return bin
}

func readRun(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var document map[string]any
	require.NoError(t, json.Unmarshal(data, &document))
	return document["runs"].([]any)[0].(map[string]any)
}

func TestRun_FilesPMDCouldNotParseMakeTheRunIncompleteAndKeepTheFindings(t *testing.T) {
	pmd := writePmdExiting(t, 5, realPmdParseError)
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(pmd, out, []string{"Bad.java"}))

	run := readRun(t, out)
	assert.Len(t, run["results"], 1)
	invocation := run["invocations"].([]any)[0].(map[string]any)
	assert.Equal(t, true, invocation["executionSuccessful"])
	notes := invocation["toolExecutionNotifications"].([]any)
	require.Len(t, notes, 1)
	note := notes[0].(map[string]any)
	assert.Equal(t, "warning", note["level"])
	text := note["message"].(map[string]any)["text"].(string)
	assert.Contains(t, text, "2 file(s)")
	assert.Contains(t, text, "incomplete")
	assert.Contains(t, text, "Bad.java")
	assert.Contains(t, text, "line 1, column 28")
}

func TestRun_ExitFiveWithoutAReadableReportIsFailed(t *testing.T) {
	pmd := writePmdExiting(t, 5, "not json")
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(pmd, out, []string{"Bad.java"}))

	invocation := readRun(t, out)["invocations"].([]any)[0].(map[string]any)
	assert.Equal(t, false, invocation["executionSuccessful"])
}

func TestRun_AnyOtherExitCodeStaysFailed(t *testing.T) {
	pmd := writePmdExiting(t, 1, realPmdParseError)
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(pmd, out, []string{"Bad.java"}))

	invocation := readRun(t, out)["invocations"].([]any)[0].(map[string]any)
	assert.Equal(t, false, invocation["executionSuccessful"])
}

func TestRun_RealPMDWithAFileItCannotParseIsIncomplete(t *testing.T) {
	pmd, err := exec.LookPath("pmd")
	if err != nil {
		t.Skip("pmd is not available in this environment")
	}
	dir := t.TempDir()
	bad := filepath.Join(dir, "Bad.java")
	ok := filepath.Join(dir, "Ok.java")
	require.NoError(t, os.WriteFile(bad, []byte("public class Bad { void f( { } }\n"), 0o644))
	require.NoError(t, os.WriteFile(ok, []byte("public class Ok { void f() { int x = 1; } }\n"), 0o644))
	out := filepath.Join(dir, "out.sarif")

	require.NoError(t, run(pmd, out, []string{bad, ok}))

	run := readRun(t, out)
	assert.NotEmpty(t, run["results"])
	invocation := run["invocations"].([]any)[0].(map[string]any)
	assert.Equal(t, true, invocation["executionSuccessful"])
	notes := invocation["toolExecutionNotifications"].([]any)
	require.Len(t, notes, 1)
	assert.Equal(t, "warning", notes[0].(map[string]any)["level"])
	assert.Contains(t, notes[0].(map[string]any)["message"].(map[string]any)["text"], "Bad.java")
}

func TestRun_ExitFiveWithoutNotificationsStillSaysTheRunIsIncomplete(t *testing.T) {
	pmd := writePmdExiting(t, 5, `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"PMD"}},"results":[]}]}`)
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(pmd, out, []string{"Bad.java"}))

	invocation := readRun(t, out)["invocations"].([]any)[0].(map[string]any)
	assert.Equal(t, true, invocation["executionSuccessful"])
	notes := invocation["toolExecutionNotifications"].([]any)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0].(map[string]any)["message"].(map[string]any)["text"], "recoverable errors")
}

func TestRun_APMDThatCannotBeStartedIsFailed(t *testing.T) {
	notExecutable := filepath.Join(t.TempDir(), "pmd")
	require.NoError(t, os.WriteFile(notExecutable, []byte("#!/bin/sh\n"), 0o644))
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(notExecutable, out, []string{"Bad.java"}))

	invocation := readRun(t, out)["invocations"].([]any)[0].(map[string]any)
	assert.Equal(t, false, invocation["executionSuccessful"])
}

func TestRun_TheNoteNamesTheWorkspacePathNotTheSandboxOne(t *testing.T) {
	body := `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"PMD"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[` +
		`{"message":{"text":"ParseException: Parse exception in file '/p/sandbox/12/execroot/_main/svc/Bad.java' at line 1, column 28"}}]}]}]}`
	pmd := writePmdExiting(t, 5, body)
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(pmd, out, []string{"Bad.java"}))

	notes := readRun(t, out)["invocations"].([]any)[0].(map[string]any)["toolExecutionNotifications"].([]any)
	text := notes[0].(map[string]any)["message"].(map[string]any)["text"].(string)
	assert.Contains(t, text, "in file 'svc/Bad.java' at line 1")
	assert.NotContains(t, text, "execroot")
}
