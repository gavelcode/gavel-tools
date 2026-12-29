package wrapper

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/gavelcode/gavel-tools/lint/sarif"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFakeScript(t *testing.T, exitCode int) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-pmd")
	script := fmt.Sprintf("#!/bin/sh\necho '<?xml version=\"1.0\" encoding=\"UTF-8\"?><pmd-cpd></pmd-cpd>'\nexit %d\n", exitCode)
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

	err := run(pmd, "/dev/null/impossible/out.sarif", 100, []string{"Test.java"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create output dir")
}

func TestRun_PmdNotFound(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run("", out, 100, []string{"Test.java"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "pmd not found")
}

func TestRun_PmdFoundInPath(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "pmd")
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\necho '<?xml version=\"1.0\" encoding=\"UTF-8\"?><pmd-cpd></pmd-cpd>'\nexit 0\n"), 0o755))
	t.Setenv("PATH", tmp)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run("", out, 100, []string{"Test.java"})

	require.NoError(t, err)
}

func TestRun_CommandError(t *testing.T) {
	pmd := writeFakeScript(t, 1)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run(pmd, out, 100, []string{"Test.java"})

	require.NoError(t, err)
	data, readErr := os.ReadFile(out)
	require.NoError(t, readErr)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestRun_CreateXMLOutputError(t *testing.T) {
	pmd := writeFakeScript(t, 0)
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	require.NoError(t, os.MkdirAll(outDir, 0o755))
	require.NoError(t, os.Chmod(outDir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(outDir, 0o755) })

	err := run(pmd, filepath.Join(outDir, "result.sarif"), 100, []string{"Test.java"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create xml output")
}

func TestReadCPDXML_ValidFile(t *testing.T) {
	content := `<?xml version="1.0" encoding="UTF-8"?>
<pmd-cpd>
  <duplication lines="6" tokens="75">
    <file line="10" path="src/Foo.java"/>
    <file line="20" path="src/Bar.java"/>
    <codefragment><![CDATA[public void doSomething() { }]]></codefragment>
  </duplication>
</pmd-cpd>`
	path := filepath.Join(t.TempDir(), "cpd.xml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))

	doc, err := readCPDXML(path)

	require.NoError(t, err)
	require.Len(t, doc.Duplications, 1)
	assert.Equal(t, 6, doc.Duplications[0].Lines)
}

func TestReadCPDXML_MissingFile(t *testing.T) {
	_, err := readCPDXML("/nonexistent/cpd.xml")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "read cpd xml")
}

func TestReadCPDXML_InvalidXML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.xml")
	require.NoError(t, os.WriteFile(path, []byte("not xml"), 0o644))

	_, err := readCPDXML(path)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "decode cpd xml")
}

func TestParseCPDXML(t *testing.T) {
	raw := `<?xml version="1.0" encoding="UTF-8"?>
<pmd-cpd>
  <duplication lines="6" tokens="75">
    <file line="10" path="src/Foo.java"/>
    <file line="20" path="src/Bar.java"/>
    <codefragment><![CDATA[public void doSomething() { }]]></codefragment>
  </duplication>
</pmd-cpd>`

	var doc pmdCPD
	require.NoError(t, xml.Unmarshal([]byte(raw), &doc))

	require.Len(t, doc.Duplications, 1)
	assert.Equal(t, 6, doc.Duplications[0].Lines)
	assert.Equal(t, 75, doc.Duplications[0].Tokens)
	require.Len(t, doc.Duplications[0].Files, 2)
	assert.Equal(t, 10, doc.Duplications[0].Files[0].Line)
	assert.Equal(t, "src/Foo.java", doc.Duplications[0].Files[0].Path)
}

func TestToSARIF(t *testing.T) {
	doc := pmdCPD{
		Duplications: []duplication{
			{
				Lines: 6, Tokens: 75,
				Files: []cpdFile{{Line: 10, Path: "src/Foo.java"}, {Line: 20, Path: "src/Bar.java"}},
			},
			{
				Lines: 3, Tokens: 40,
				Files: []cpdFile{{Line: 1, Path: "src/Baz.java"}, {Line: 5, Path: "src/Qux.java"}},
			},
		},
	}

	got := toSARIF(doc)

	assert.Equal(t, "2.1.0", got.Version)
	require.Len(t, got.Runs, 1)
	assert.Equal(t, "CPD", got.Runs[0].Tool.Driver.Name)
	require.Len(t, got.Runs[0].Results, 2)
	first := got.Runs[0].Results[0]
	assert.Equal(t, "cpd/duplicate-code", first.RuleID)
	assert.Equal(t, "warning", first.Level)
	assert.Contains(t, first.Message.Text, "6 lines")
	assert.Contains(t, first.Message.Text, "75 tokens")
	require.Len(t, first.Locations, 2)
}

func TestToSARIFEmptyDuplications(t *testing.T) {
	got := toSARIF(pmdCPD{})

	require.Len(t, got.Runs, 1)
	assert.Empty(t, got.Runs[0].Results)
}

func TestToResultMessage(t *testing.T) {
	dup := duplication{
		Lines: 10, Tokens: 120,
		Files: []cpdFile{
			{Line: 1, Path: "src/main/java/com/example/Alpha.java"},
			{Line: 50, Path: "src/main/java/com/example/Beta.java"},
		},
	}

	got := toResult(dup)

	assert.Equal(t, "Duplicated block of 10 lines (120 tokens) across Alpha.java, Beta.java.", got.Message.Text)
}

func TestWriteSARIF_Success(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.sarif")
	doc := sarifLog{Version: "2.1.0", Runs: []sarifRun{{
		Tool:    sarifTool{Driver: sarifDriver{Name: "CPD"}},
		Results: []sarifResult{},
	}}}

	err := writeSARIF(path, doc)

	require.NoError(t, err)
	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal(data, &parsed))
	assert.Equal(t, "2.1.0", parsed["version"])
}

func TestWriteSARIF_CreateError(t *testing.T) {
	err := writeSARIF("/dev/null/impossible/out.sarif", sarifLog{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create sarif")
}

func TestWriteFileList(t *testing.T) {
	files := []string{"/src/Foo.java", "/src/Bar.java"}

	path, err := writeFileList(files)
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Remove(path) })

	body, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Contains(t, string(body), "/src/Foo.java\n")
	assert.Contains(t, string(body), "/src/Bar.java\n")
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

	_, ok := lookupEnv(env, "JAVA_HOME")

	assert.False(t, ok)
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

const realCPDLexError = `<?xml version="1.0" encoding="UTF-8"?>
<pmd-cpd xmlns="https://pmd-code.org/schema/cpd-report" pmdVersion="7.24.0" version="1.0.0">
   <file path="/ws/svc/Ok.java" totalNumberOfTokens="15"/>
   <error filename="/ws/svc/Lex.java"
          msg="LexException: Lexical error in file 'Lex.java' at line 3, column 1: &lt;EOF&gt; after : &#34;\&#34;abc; }\n&#34; (in lexical state DEFAULT)">net.sourceforge.pmd.lang.ast.LexException: Lexical error
	at net.sourceforge.pmd.lang.ast.InternalApiBridge.newLexException(InternalApiBridge.java:25)
</error>
   <error filename="/ws/svc/Lex2.java" msg="LexException: second"></error>
</pmd-cpd>`

func decodeCPD(t *testing.T, body string) pmdCPD {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cpd.xml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	report, err := readCPDXML(path)
	require.NoError(t, err)
	return report
}

func TestToSARIF_FilesCPDCouldNotReadMakeTheRunIncomplete(t *testing.T) {
	got := toSARIF(decodeCPD(t, realCPDLexError))

	invocation := got.Runs[0].Invocations[0]
	assert.True(t, invocation.ExecutionSuccessful)
	require.Len(t, invocation.ToolExecutionNotifications, 1)
	note := invocation.ToolExecutionNotifications[0]
	assert.Equal(t, "warning", note.Level)
	assert.Contains(t, note.Message.Text, "2 file(s)")
	assert.Contains(t, note.Message.Text, "incomplete")
	assert.Contains(t, note.Message.Text, "/ws/svc/Lex.java")
	assert.Contains(t, note.Message.Text, "Lexical error in file 'Lex.java' at line 3, column 1")
}

func TestToSARIF_NoErrorElementsIsASuccessfulRun(t *testing.T) {
	got := toSARIF(decodeCPD(t, `<pmd-cpd><file path="/ws/a.java" totalNumberOfTokens="3"/></pmd-cpd>`))

	assert.True(t, got.Runs[0].Invocations[0].ExecutionSuccessful)
	assert.Empty(t, got.Runs[0].Invocations[0].ToolExecutionNotifications)
}

func TestRun_RealCPDWithAFileItCannotLexIsIncomplete(t *testing.T) {
	pmd, err := exec.LookPath("pmd")
	if err != nil {
		t.Skip("pmd is not available in this environment")
	}
	dir := t.TempDir()
	lex := filepath.Join(dir, "Lex.java")
	ok := filepath.Join(dir, "Ok.java")
	require.NoError(t, os.WriteFile(lex, []byte("public class Lex { String s = \"abc; }\n"), 0o644))
	require.NoError(t, os.WriteFile(ok, []byte("public class Ok { void f() { int x = 1; } }\n"), 0o644))
	out := filepath.Join(dir, "out.sarif")

	require.NoError(t, run(pmd, out, 100, []string{lex, ok}))

	data, readErr := os.ReadFile(out)
	require.NoError(t, readErr)
	var document struct {
		Runs []struct {
			Invocations []sarif.Invocation `json:"invocations"`
		} `json:"runs"`
	}
	require.NoError(t, json.Unmarshal(data, &document))
	invocation := document.Runs[0].Invocations[0]
	assert.True(t, invocation.ExecutionSuccessful)
	require.Len(t, invocation.ToolExecutionNotifications, 1)
	assert.Contains(t, invocation.ToolExecutionNotifications[0].Message.Text, "Lex.java")
}

func TestRun_ExitFiveWithTheReportOnStdoutIsIncompleteNotFailed(t *testing.T) {
	dir := t.TempDir()
	xmlFile := filepath.Join(dir, "report.xml")
	require.NoError(t, os.WriteFile(xmlFile, []byte(realCPDLexError), 0o644))
	pmd := filepath.Join(dir, "fake-pmd")
	require.NoError(t, os.WriteFile(pmd, []byte(fmt.Sprintf("#!/bin/sh\ncat %s\nexit 5\n", xmlFile)), 0o755))
	out := filepath.Join(dir, "out.sarif")

	require.NoError(t, run(pmd, out, 100, []string{"Lex.java"}))

	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"executionSuccessful": true`)
	assert.Contains(t, string(data), "2 file(s) could not be read by CPD")
}

func TestRun_ExitOneStaysFailed(t *testing.T) {
	dir := t.TempDir()
	xmlFile := filepath.Join(dir, "report.xml")
	require.NoError(t, os.WriteFile(xmlFile, []byte(realCPDLexError), 0o644))
	pmd := filepath.Join(dir, "fake-pmd")
	require.NoError(t, os.WriteFile(pmd, []byte(fmt.Sprintf("#!/bin/sh\ncat %s\nexit 1\n", xmlFile)), 0o755))
	out := filepath.Join(dir, "out.sarif")

	require.NoError(t, run(pmd, out, 100, []string{"Lex.java"}))

	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestRun_ACPDThatCannotBeStartedIsFailed(t *testing.T) {
	notExecutable := filepath.Join(t.TempDir(), "pmd")
	require.NoError(t, os.WriteFile(notExecutable, []byte("#!/bin/sh\n"), 0o644))
	out := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, run(notExecutable, out, 100, []string{"Lex.java"}))

	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestToSARIF_TheNoteNamesTheWorkspacePathNotTheSandboxOne(t *testing.T) {
	body := `<pmd-cpd><error filename="/p/sandbox/12/execroot/_main/svc/Lex.java" msg="LexException: Lexical error in file '/p/sandbox/12/execroot/_main/svc/Lex.java' at line 3"></error></pmd-cpd>`

	got := toSARIF(decodeCPD(t, body))

	text := got.Runs[0].Invocations[0].ToolExecutionNotifications[0].Message.Text
	assert.Contains(t, text, "First: svc/Lex.java: LexException: Lexical error in file 'svc/Lex.java' at line 3")
	assert.NotContains(t, text, "execroot")
}
