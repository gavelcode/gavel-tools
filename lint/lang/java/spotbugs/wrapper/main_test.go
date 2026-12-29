package wrapper

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFakeScript(t *testing.T, exitCode int) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-spotbugs")
	script := fmt.Sprintf(`#!/bin/sh
OUTPUT=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -output) OUTPUT="$2"; shift 2;;
    *) shift;;
  esac
done
if [ -n "$OUTPUT" ]; then
  echo '<?xml version="1.0" encoding="UTF-8"?><BugCollection version="test"></BugCollection>' > "$OUTPUT"
fi
exit %d
`, exitCode)
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))
	return bin
}

func TestExecute_MissingOut(t *testing.T) {
	toolArgs := []string{"app.jar"}

	code := Main(toolArgs)

	assert.Equal(t, 2, code)
}

func TestExecute_MissingJars(t *testing.T) {
	toolArgs := []string{"--out", "/tmp/out.sarif"}

	code := Main(toolArgs)

	assert.Equal(t, 2, code)
}

func TestExecute_RunError(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	toolArgs := []string{"--out", "/tmp/out.sarif", "app.jar"}

	code := Main(toolArgs)

	assert.Equal(t, 1, code)
}

func TestExecute_Success(t *testing.T) {
	sb := writeFakeScript(t, 0)
	out := filepath.Join(t.TempDir(), "out.sarif")
	toolArgs := []string{"--spotbugs", sb, "--out", out, "app.jar"}

	code := Main(toolArgs)

	assert.Equal(t, 0, code)
}

func TestRun_MkdirAllError(t *testing.T) {
	sb := writeFakeScript(t, 0)

	err := run(sb, "/dev/null/impossible/out.sarif", []string{"app.jar"}, nil, "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create output dir")
}

func TestRun_SpotbugsNotFound(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run("", out, []string{"app.jar"}, nil, "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "spotbugs not found")
}

func TestRun_CommandError(t *testing.T) {
	sb := writeFakeScript(t, 1)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run(sb, out, []string{"app.jar"}, nil, "")

	require.NoError(t, err)
	data, readErr := os.ReadFile(out)
	require.NoError(t, readErr)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestRun_SpotbugsFoundInPath(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "spotbugs")
	script := `#!/bin/sh
OUTPUT=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -output) OUTPUT="$2"; shift 2;;
    *) shift;;
  esac
done
if [ -n "$OUTPUT" ]; then
  echo '<?xml version="1.0" encoding="UTF-8"?><BugCollection version="test"></BugCollection>' > "$OUTPUT"
fi
exit 0
`
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))
	t.Setenv("PATH", tmp)
	out := filepath.Join(t.TempDir(), "out", "result.sarif")

	err := run("", out, []string{"app.jar"}, nil, "")

	require.NoError(t, err)
}

func TestReadXML_ValidFile(t *testing.T) {
	content := `<?xml version="1.0" encoding="UTF-8"?>
<BugCollection version="4.9.8">
  <BugInstance type="NP_NULL" priority="1" category="CORRECTNESS">
    <ShortMessage>Null pointer</ShortMessage>
    <LongMessage>Possible null pointer dereference</LongMessage>
    <SourceLine sourcepath="Foo.java" start="10" end="10"/>
  </BugInstance>
</BugCollection>`
	tmp := t.TempDir()
	path := filepath.Join(tmp, "spotbugs.xml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))

	doc, err := readXML(path)

	require.NoError(t, err)
	assert.Equal(t, "4.9.8", doc.Version)
	require.Len(t, doc.Bugs, 1)
	assert.Equal(t, "NP_NULL", doc.Bugs[0].Type)
	assert.Equal(t, "Foo.java", doc.Bugs[0].SourceLine[0].SourcePath)
}

func TestReadXML_MissingFile(t *testing.T) {
	_, err := readXML("/nonexistent/path.xml")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "read spotbugs xml")
}

func TestReadXML_InvalidXML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.xml")
	require.NoError(t, os.WriteFile(path, []byte("not xml at all {{{"), 0o644))

	_, err := readXML(path)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "decode spotbugs xml")
}

func TestToSARIF_StructuresOutput(t *testing.T) {
	doc := bugCollection{
		Version: "4.9.8",
		Bugs: []bugInstance{
			{
				Type: "NP_NULL_ON_SOME_PATH", Priority: "1", Category: "CORRECTNESS",
				Short: "Null deref", LongMessage: "Possible null pointer dereference of x",
				SourceLine: []sourceLine{{SourcePath: "Foo.java", Start: 10, End: 10}},
			},
		},
	}

	sarif := toSARIF(doc, nil)

	assert.Equal(t, "2.1.0", sarif.Version)
	require.Len(t, sarif.Runs, 1)
	run := sarif.Runs[0]
	assert.Equal(t, "SpotBugs", run.Tool.Driver.Name)
	assert.Equal(t, "4.9.8", run.Tool.Driver.Version)
	require.Len(t, run.Tool.Driver.Rules, 1)
	assert.Equal(t, "NP_NULL_ON_SOME_PATH", run.Tool.Driver.Rules[0].ID)
	assert.Equal(t, "CORRECTNESS", run.Tool.Driver.Rules[0].Name)
	require.Len(t, run.Results, 1)
	assert.Equal(t, "NP_NULL_ON_SOME_PATH", run.Results[0].RuleID)
}

func TestToSARIF_EmptyBugs(t *testing.T) {
	sarif := toSARIF(bugCollection{Version: "4.9.8"}, nil)

	require.Len(t, sarif.Runs, 1)
	assert.Empty(t, sarif.Runs[0].Results)
	assert.Empty(t, sarif.Runs[0].Tool.Driver.Rules)
}

func TestToSARIF_MultipleBugs(t *testing.T) {
	doc := bugCollection{
		Version: "4.8.0",
		Bugs: []bugInstance{
			{Type: "NP_NULL", Priority: "1", Category: "CORRECTNESS", Short: "Null", LongMessage: "Null deref",
				SourceLine: []sourceLine{{SourcePath: "Foo.java", Start: 1, End: 1}}},
			{Type: "DLS_DEAD_LOCAL_STORE", Priority: "2", Category: "STYLE", Short: "Dead store", LongMessage: "Dead store to x",
				SourceLine: []sourceLine{{SourcePath: "Bar.java", Start: 10, End: 12}}},
		},
	}

	sarif := toSARIF(doc, nil)

	require.Len(t, sarif.Runs[0].Results, 2)
	assert.Equal(t, "error", sarif.Runs[0].Results[0].Level)
	assert.Equal(t, "warning", sarif.Runs[0].Results[1].Level)
}

func TestToResult_UsesLongMessage(t *testing.T) {
	bug := bugInstance{
		Type: "NP_NULL_ON_SOME_PATH", Priority: "1",
		LongMessage: "Possible null pointer dereference", Short: "Null dereference",
		SourceLine: []sourceLine{{SourcePath: "Foo.java", Start: 5, End: 5}},
	}

	result := toResult(bug, nil)

	assert.Equal(t, "NP_NULL_ON_SOME_PATH", result.RuleID)
	assert.Equal(t, "error", result.Level)
	assert.Equal(t, "Possible null pointer dereference", result.Message.Text)
}

func TestToResult_FallsBackToShortMessage(t *testing.T) {
	bug := bugInstance{
		Type: "NP_NULL_ON_SOME_PATH", Priority: "2",
		Short: "Null dereference",
	}

	result := toResult(bug, nil)

	assert.Equal(t, "Null dereference", result.Message.Text)
	assert.Equal(t, "warning", result.Level)
}

func TestLocationsFor_Empty(t *testing.T) {
	assert.Nil(t, locationsFor(bugInstance{}, nil))
}

func TestLocationsFor_EmptySourcePath(t *testing.T) {
	lines := []sourceLine{{SourcePath: "", Start: 1, End: 5}}

	assert.Nil(t, locationsFor(bugInstance{SourceLine: lines}, nil))
}

func TestLocationsFor_UsesFirstLine(t *testing.T) {
	lines := []sourceLine{
		{SourcePath: "com/example/Foo.java", Start: 10, End: 15},
		{SourcePath: "com/example/Bar.java", Start: 20, End: 25},
	}

	locs := locationsFor(bugInstance{SourceLine: lines}, nil)

	require.Len(t, locs, 1)
	assert.Equal(t, "com/example/Foo.java", locs[0].PhysicalLocation.ArtifactLocation.URI)
	assert.Equal(t, 10, locs[0].PhysicalLocation.Region.StartLine)
	assert.Equal(t, 15, locs[0].PhysicalLocation.Region.EndLine)
}

func TestLevelForPriority_Error(t *testing.T) {
	assert.Equal(t, "error", levelForPriority("1"))
}

func TestLevelForPriority_Warning(t *testing.T) {
	assert.Equal(t, "warning", levelForPriority("2"))
}

func TestLevelForPriority_Note(t *testing.T) {
	assert.Equal(t, "note", levelForPriority("3"))
}

func TestLevelForPriority_UnknownDefaultsToNote(t *testing.T) {
	assert.Equal(t, "note", levelForPriority("99"))
}

func TestRuleList(t *testing.T) {
	rules := map[string]sarifRule{
		"A": {ID: "A", ShortDescription: sarifMessage{Text: "rule A"}},
	}

	got := ruleList(rules)

	require.Len(t, got, 1)
	assert.Equal(t, "A", got[0].ID)
}

func TestRuleList_Empty(t *testing.T) {
	got := ruleList(map[string]sarifRule{})

	assert.Empty(t, got)
}

func TestWriteSARIF_CreatesValidFile(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "out.sarif")
	doc := sarifLog{Version: "2.1.0", Runs: []sarifRun{{
		Tool:    sarifTool{Driver: sarifDriver{Name: "SpotBugs"}},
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

func TestResolveBazelExternal_ExistingPath(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "spotbugs")
	require.NoError(t, os.WriteFile(bin, []byte("x"), 0o755))

	got := resolveBazelExternal(bin)

	assert.Equal(t, bin, got)
}

func TestResolveBazelExternal_NonExistentPath(t *testing.T) {
	got := resolveBazelExternal("/nonexistent/spotbugs")

	assert.Equal(t, "/nonexistent/spotbugs", got)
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

func TestLocationsFor_MapsThePackagePathToTheWorkspaceSource(t *testing.T) {
	bug := bugInstance{SourceLine: []sourceLine{{SourcePath: "com/acme/Foo.java", Start: 8, End: 8}}}
	sources := []string{"svc/src/main/java/com/acme/Bar.java", "svc/src/main/java/com/acme/Foo.java"}

	locs := locationsFor(bug, sources)

	require.Len(t, locs, 1)
	assert.Equal(t, "svc/src/main/java/com/acme/Foo.java", locs[0].PhysicalLocation.ArtifactLocation.URI)
	assert.Equal(t, 8, locs[0].PhysicalLocation.Region.StartLine)
}

func TestLocationsFor_KeepsThePathWhenNoSourceMatches(t *testing.T) {
	bug := bugInstance{SourceLine: []sourceLine{{SourcePath: "com/acme/Foo.java", Start: 8, End: 8}}}

	locs := locationsFor(bug, []string{"svc/src/main/java/com/acme/Other.java"})

	assert.Equal(t, "com/acme/Foo.java", locs[0].PhysicalLocation.ArtifactLocation.URI)
}

func TestLocationsFor_DoesNotMatchInTheMiddleOfAPathElement(t *testing.T) {
	bug := bugInstance{SourceLine: []sourceLine{{SourcePath: "com/acme/Foo.java", Start: 8, End: 8}}}

	locs := locationsFor(bug, []string{"svc/src/xcom/acme/Foo.java"})

	assert.Equal(t, "com/acme/Foo.java", locs[0].PhysicalLocation.ArtifactLocation.URI)
}

func TestLocationsFor_TakesTheLineOfTheMethodWhenTheBugHasNone(t *testing.T) {
	bug := bugInstance{
		Classes: []located{{SourceLine: []sourceLine{{SourcePath: "com/acme/Foo.java", Start: 5, End: 15}}}},
		Methods: []located{{SourceLine: []sourceLine{{SourcePath: "com/acme/Foo.java", Start: 11, End: 13}}}},
	}

	locs := locationsFor(bug, nil)

	require.Len(t, locs, 1)
	assert.Equal(t, 11, locs[0].PhysicalLocation.Region.StartLine)
	assert.Equal(t, 13, locs[0].PhysicalLocation.Region.EndLine)
}

func TestLocationsFor_TakesTheLineOfTheClassWhenThereIsNoMethod(t *testing.T) {
	bug := bugInstance{
		Classes: []located{{SourceLine: []sourceLine{{SourcePath: "com/acme/Foo.java", Start: 5, End: 15}}}},
	}

	locs := locationsFor(bug, nil)

	require.Len(t, locs, 1)
	assert.Equal(t, 5, locs[0].PhysicalLocation.Region.StartLine)
}

func TestLocationsFor_PrefersALineOverAPathWithoutOne(t *testing.T) {
	bug := bugInstance{
		SourceLine: []sourceLine{{SourcePath: "com/acme/Foo.java"}},
		Methods:    []located{{SourceLine: []sourceLine{{SourcePath: "com/acme/Foo.java", Start: 11, End: 13}}}},
	}

	locs := locationsFor(bug, nil)

	assert.Equal(t, 11, locs[0].PhysicalLocation.Region.StartLine)
}

const realErrorsXML = `<?xml version="1.0" encoding="UTF-8"?>
<BugCollection version="4.9.8">
  <Errors errors="2" missingClasses="0">
    <Error>
      <ErrorMessage>Invalid class resource com/acme/Broken.class in /w/bad.jar:com/acme/Broken.class</ErrorMessage>
      <Exception>edu.umd.cs.findbugs.classfile.InvalidClassFileFormatException: Classfile header isn&apos;t 0xCAFEBABE</Exception>
      <StackTrace>edu.umd.cs.findbugs.classfile.engine.ClassParser.parse(ClassParser.java:92)</StackTrace>
    </Error>
    <Error>
      <ErrorMessage>Error scanning com/acme/Broken for referenced classes</ErrorMessage>
    </Error>
  </Errors>
</BugCollection>`

const realMissingClassesXML = `<?xml version="1.0" encoding="UTF-8"?>
<BugCollection version="4.9.8">
  <Errors errors="0" missingClasses="1">
    <MissingClass>dep.Dep</MissingClass>
  </Errors>
</BugCollection>`

func decode(t *testing.T, body string) bugCollection {
	t.Helper()
	path := filepath.Join(t.TempDir(), "spotbugs.xml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	doc, err := readXML(path)
	require.NoError(t, err)
	return doc
}

func TestToSARIF_AnAnalysisErrorMakesTheRunIncomplete(t *testing.T) {
	sarif := toSARIF(decode(t, realErrorsXML), nil)

	invocation := sarif.Runs[0].Invocations[0]
	assert.True(t, invocation.ExecutionSuccessful)
	require.Len(t, invocation.ToolExecutionNotifications, 1)
	note := invocation.ToolExecutionNotifications[0]
	assert.Equal(t, "warning", note.Level)
	assert.Contains(t, note.Message.Text, "2 analysis error(s)")
	assert.Contains(t, note.Message.Text, "incomplete")
	assert.Contains(t, note.Message.Text, "Invalid class resource com/acme/Broken.class")
}

func TestToSARIF_MissingClassesAloneDoNotMakeTheRunIncomplete(t *testing.T) {
	sarif := toSARIF(decode(t, realMissingClassesXML), nil)

	invocation := sarif.Runs[0].Invocations[0]
	assert.True(t, invocation.ExecutionSuccessful)
	assert.Empty(t, invocation.ToolExecutionNotifications)
}

func TestRun_PassesTheAuxClasspathToSpotBugs(t *testing.T) {
	dir := t.TempDir()
	recorded := filepath.Join(dir, "args")
	bin := filepath.Join(dir, "spotbugs")
	script := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %s
OUTPUT=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -output) OUTPUT="$2"; shift 2;;
    *) shift;;
  esac
done
echo '<BugCollection version="test"></BugCollection>' > "$OUTPUT"
`, recorded)
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))

	require.NoError(t, run(bin, filepath.Join(dir, "out.sarif"), []string{"app.jar"}, nil, "dep/a.jar:dep/b.jar"))

	args, err := os.ReadFile(recorded)
	require.NoError(t, err)
	assert.Contains(t, string(args), "-auxclasspath\ndep/a.jar:dep/b.jar\n")
}

func TestRun_NoAuxClasspathAddsNoFlag(t *testing.T) {
	dir := t.TempDir()
	recorded := filepath.Join(dir, "args")
	bin := filepath.Join(dir, "spotbugs")
	script := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > %s
OUTPUT=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -output) OUTPUT="$2"; shift 2;;
    *) shift;;
  esac
done
echo '<BugCollection version="test"></BugCollection>' > "$OUTPUT"
`, recorded)
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))

	require.NoError(t, run(bin, filepath.Join(dir, "out.sarif"), []string{"app.jar"}, nil, ""))

	args, err := os.ReadFile(recorded)
	require.NoError(t, err)
	assert.NotContains(t, string(args), "-auxclasspath")
}

func TestMain_SourcesAndAuxClasspathAreFlags(t *testing.T) {
	sb := writeFakeScript(t, 0)
	out := filepath.Join(t.TempDir(), "out.sarif")

	code := Main([]string{"--spotbugs", sb, "--out", out, "--src", "a/B.java", "--src", "a/C.java", "--auxclasspath", "x.jar", "app.jar"})

	assert.Equal(t, 0, code)
}

func realSpotBugs(t *testing.T) (javac, spotbugs string) {
	t.Helper()
	javac, javacErr := exec.LookPath("javac")
	spotbugs, spotbugsErr := exec.LookPath("spotbugs")
	if javacErr != nil || spotbugsErr != nil {
		t.Skip("javac and spotbugs are not available in this environment")
	}
	return javac, spotbugs
}

func buildJar(t *testing.T, javac, root string, source string, extra map[string][]byte) string {
	t.Helper()
	classes := filepath.Join(root, "classes")
	require.NoError(t, os.MkdirAll(classes, 0o755))
	output, err := exec.Command(javac, "-g", "-d", classes, source).CombinedOutput()
	require.NoError(t, err, string(output))
	jarPath := filepath.Join(root, "app.jar")
	jarFile, err := os.Create(jarPath)
	require.NoError(t, err)
	archive := zip.NewWriter(jarFile)
	require.NoError(t, filepath.WalkDir(classes, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		body, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		relative, _ := filepath.Rel(classes, path)
		writer, createErr := archive.Create(filepath.ToSlash(relative))
		require.NoError(t, createErr)
		_, writeErr := writer.Write(body)
		return writeErr
	}))
	for name, body := range extra {
		writer, createErr := archive.Create(name)
		require.NoError(t, createErr)
		_, writeErr := writer.Write(body)
		require.NoError(t, writeErr)
	}
	require.NoError(t, archive.Close())
	require.NoError(t, jarFile.Close())
	return jarPath
}

const realFoo = `package com.acme;

public class Foo {
    public boolean same(String a) {
        return a == "x";
    }
}
`

func TestRun_RealSpotBugsReportsTheWorkspacePathOfTheSource(t *testing.T) {
	javac, _ := realSpotBugs(t)
	root := t.TempDir()
	source := filepath.Join(root, "svc", "src", "com", "acme", "Foo.java")
	require.NoError(t, os.MkdirAll(filepath.Dir(source), 0o755))
	require.NoError(t, os.WriteFile(source, []byte(realFoo), 0o644))
	jar := buildJar(t, javac, root, source, nil)
	out := filepath.Join(root, "out.sarif")

	require.NoError(t, run("", out, []string{jar}, []string{"svc/src/com/acme/Foo.java"}, ""))

	data, err := os.ReadFile(out)
	require.NoError(t, err)
	var document struct {
		Runs []struct {
			Results []struct {
				RuleID    string `json:"ruleId"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
		} `json:"runs"`
	}
	require.NoError(t, json.Unmarshal(data, &document))
	require.NotEmpty(t, document.Runs[0].Results)
	assert.Equal(t, "svc/src/com/acme/Foo.java", document.Runs[0].Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI)
}

func TestRun_RealSpotBugsWithAnUnreadableClassIsIncomplete(t *testing.T) {
	javac, _ := realSpotBugs(t)
	root := t.TempDir()
	source := filepath.Join(root, "com", "acme", "Foo.java")
	require.NoError(t, os.MkdirAll(filepath.Dir(source), 0o755))
	require.NoError(t, os.WriteFile(source, []byte(realFoo), 0o644))
	jar := buildJar(t, javac, root, source, map[string][]byte{"com/acme/Broken.class": []byte("garbage")})
	out := filepath.Join(root, "out.sarif")

	require.NoError(t, run("", out, []string{jar}, nil, ""))

	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"executionSuccessful": true`)
	assert.Contains(t, string(data), "analysis error(s)")
}

func TestLocationsFor_KeepsAPathWithoutALineWhenThereIsNothingBetter(t *testing.T) {
	bug := bugInstance{SourceLine: []sourceLine{{SourcePath: "com/acme/Foo.java"}}}

	locs := locationsFor(bug, nil)

	require.Len(t, locs, 1)
	assert.Equal(t, "com/acme/Foo.java", locs[0].PhysicalLocation.ArtifactLocation.URI)
}

func TestToSARIF_ErrorElementsWithoutACountAreStillCounted(t *testing.T) {
	body := `<BugCollection version="4.9.8"><Errors><Error><ErrorMessage>boom</ErrorMessage></Error></Errors></BugCollection>`

	sarif := toSARIF(decode(t, body), nil)

	notes := sarif.Runs[0].Invocations[0].ToolExecutionNotifications
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0].Message.Text, "1 analysis error(s)")
	assert.Contains(t, notes[0].Message.Text, "boom")
}

func TestToSARIF_ACountWithoutMessagesStillMakesTheRunIncomplete(t *testing.T) {
	body := `<BugCollection version="4.9.8"><Errors errors="3"></Errors></BugCollection>`

	sarif := toSARIF(decode(t, body), nil)

	notes := sarif.Runs[0].Invocations[0].ToolExecutionNotifications
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0].Message.Text, "3 analysis error(s)")
	assert.NotContains(t, notes[0].Message.Text, "First")
}

func TestToSARIF_TheNoteNamesTheWorkspacePathNotTheSandboxOne(t *testing.T) {
	body := `<BugCollection version="4.9.8"><Errors errors="1"><Error><ErrorMessage>Invalid class resource a/B.class in /p/sandbox/12/execroot/_main/svc/app.jar:a/B.class</ErrorMessage></Error></Errors></BugCollection>`

	sarif := toSARIF(decode(t, body), nil)

	text := sarif.Runs[0].Invocations[0].ToolExecutionNotifications[0].Message.Text
	assert.Contains(t, text, "in svc/app.jar:a/B.class")
	assert.NotContains(t, text, "execroot")
}
