package wrapper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var cleanScript = map[string]string{"pkg/a.sh": "#!/bin/sh\n:\n"}

func TestMainWithoutOutputIsMisuse(t *testing.T) {
	assert.Equal(t, 2, Main([]string{"a.sh"}))
}

func TestMainWithoutFilesIsMisuse(t *testing.T) {
	assert.Equal(t, 2, Main([]string{"--out", "x.sarif"}))
}

func TestMainWithAnUnknownFlagIsMisuse(t *testing.T) {
	assert.Equal(t, 2, Main([]string{"--nope", "--out", "x.sarif", "a.sh"}))
}

func TestMainFailsWhenTheOutputDirectoryCannotBeCreated(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, json1(), "", 0)

	code := Main([]string{"--shellcheck", fake.binary, "--out", "/dev/null/x/out.sarif", "pkg/a.sh"})

	assert.Equal(t, 1, code)
}

func TestMainFailsWhenTheReportCannotBeWritten(t *testing.T) {
	workspace(t, cleanScript)
	require.NoError(t, os.MkdirAll("report.sarif", 0o755))
	fake := newFake(t, json1(), "", 0)

	code := Main([]string{"--shellcheck", fake.binary, "--out", "report.sarif", "pkg/a.sh"})

	assert.Equal(t, 1, code)
}

func TestACleanRunWritesASuccessfulEmptyReport(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, json1(), "", 0)

	code, report := invoke(t, fake, "pkg/a.sh")

	assert.Equal(t, 0, code)
	assert.Equal(t, "shellcheck", report.Runs[0].Tool.Driver.Name)
	assert.Empty(t, report.results())
	assert.True(t, report.successful())
	assert.Empty(t, report.notes())
}

func TestShellCheckGetsEveryFileAndNeverFollowsSourcesByItself(t *testing.T) {
	workspace(t, map[string]string{"pkg/b.sh": ":\n", "pkg/a.sh": ":\n", "lib/ctx.sh": ":\n"})
	fake := newFake(t, json1(), "", 0)

	invoke(t, fake, "--context", "lib/ctx.sh", "pkg/b.sh", "pkg/a.sh")

	assert.Equal(t, []string{
		"--format=json1", "--source-path=SCRIPTDIR", "--source-path=.", "--norc", "--",
		"lib/ctx.sh", "pkg/a.sh", "pkg/b.sh",
	}, fake.lines("args"))
}

func TestAConfigReplacesNorcWithTheCopiedFile(t *testing.T) {
	workspace(t, map[string]string{"pkg/a.sh": ":\n", ".shellcheckrc": "shell=bash\n"})
	fake := newFake(t, json1(), "", 0)

	invoke(t, fake, "--config", ".shellcheckrc", "pkg/a.sh")

	assert.Equal(t, []string{
		"--format=json1", "--source-path=SCRIPTDIR", "--source-path=.", "--rcfile=.shellcheckrc", "--",
		"pkg/a.sh",
	}, fake.lines("args"))
	assert.Equal(t, "shell=bash\n", fake.saw("rc"))
}

func TestExternalSourcesInTheConfigIsTurnedOffInTheCopyOnly(t *testing.T) {
	original := "# external-sources=true\nshell=bash external-sources=true\nenable=all\nexternal-sources=false\n"
	workspace(t, map[string]string{"pkg/a.sh": ":\n", ".shellcheckrc": original})
	fake := newFake(t, json1(), "", 0)

	invoke(t, fake, "--config", ".shellcheckrc", "pkg/a.sh")

	assert.Equal(t,
		"# external-sources=false\nshell=bash external-sources=false\nenable=all\nexternal-sources=false\n",
		fake.saw("rc"))
	onDisk, err := os.ReadFile(".shellcheckrc")
	require.NoError(t, err)
	assert.Equal(t, original, string(onDisk))
}

func TestAnEmptyConfigIsStillCopiedAndPassed(t *testing.T) {
	workspace(t, map[string]string{"pkg/a.sh": ":\n", ".shellcheckrc": ""})
	fake := newFake(t, json1(), "", 0)

	code, report := invoke(t, fake, "--config", ".shellcheckrc", "pkg/a.sh")

	assert.Equal(t, 0, code)
	assert.True(t, report.successful())
	assert.Contains(t, fake.lines("args"), "--rcfile=.shellcheckrc")
	assert.Contains(t, fake.lines("files"), "./.shellcheckrc")
	assert.Equal(t, "", fake.saw("rc"))
}

func TestTheSandboxHomeExistsAndIsEmpty(t *testing.T) {
	scratch, err := newSandbox()
	require.NoError(t, err)
	defer scratch.remove()

	require.NoError(t, scratch.stage(nil, nil))

	entries, err := os.ReadDir(scratch.home)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestASandboxThatCannotCreateItsHomeFailsToStage(t *testing.T) {
	scratch, err := newSandbox()
	require.NoError(t, err)
	defer scratch.remove()
	require.NoError(t, os.Chmod(scratch.root, 0o500))
	defer func() { _ = os.Chmod(scratch.root, 0o700) }()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}

	err = scratch.stage(nil, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "home")
}

func TestAMissingConfigFileFailsTheRun(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, json1(), "", 0)

	code, report := invoke(t, fake, "--config", "nowhere/.shellcheckrc", "pkg/a.sh")

	assert.Equal(t, 0, code)
	assert.False(t, report.successful())
	assert.Contains(t, strings.Join(report.notes(), "\n"), "nowhere/.shellcheckrc")
	assert.False(t, fake.ran())
}

func TestTheEnvironmentShellCheckSeesIsOnlyAnEmptyHome(t *testing.T) {
	workspace(t, cleanScript)
	t.Setenv("SHELLCHECK_OPTS", "--enable=all")
	t.Setenv("HOME", "/host/home")
	t.Setenv("XDG_CONFIG_HOME", "/host/config")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("LEAK", "yes")
	fake := newFake(t, json1(), "", 0)

	invoke(t, fake, "pkg/a.sh")

	seen := map[string]string{}
	for _, line := range fake.lines("env") {
		name, value, _ := strings.Cut(line, "=")
		seen[name] = value
	}
	for _, injectedByTheShell := range []string{"PWD", "OLDPWD", "SHLVL", "_"} {
		delete(seen, injectedByTheShell)
	}
	sandboxName := filepath.Base(filepath.Dir(fake.lines("cwd")[0]))
	assert.Len(t, seen, 2)
	assert.True(t, strings.HasSuffix(seen["HOME"], "/"+sandboxName+"/home"), seen["HOME"])
	assert.Equal(t, seen["HOME"], seen["XDG_CONFIG_HOME"])
}

func TestShellCheckRunsInATreeWhereAnEditorconfigEndsTheSearch(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, json1(), "", 0)

	invoke(t, fake, "pkg/a.sh")

	assert.Equal(t, []string{"./.editorconfig", "./pkg/a.sh"}, fake.lines("files"))
	assert.True(t, strings.HasSuffix(fake.lines("cwd")[0], "/tree"))
}

func TestTheSandboxIsRemovedWhateverTheOutcome(t *testing.T) {
	for name, exitCode := range map[string]int{"clean": 0, "findings": 1, "crash": 3} {
		t.Run(name, func(t *testing.T) {
			workspace(t, cleanScript)
			fake := newFake(t, json1(), "", exitCode)

			invoke(t, fake, "pkg/a.sh")

			tree := fake.lines("cwd")[0]
			_, err := os.Stat(strings.TrimSuffix(tree, "/tree"))
			assert.True(t, os.IsNotExist(err), "the temporary directory is still there")
		})
	}
}

func TestGeneratedFilesSitWhereTheirNeighboursSourceThem(t *testing.T) {
	workspace(t, map[string]string{
		"bazel-out/k8-fastbuild/bin/pkg/gen.sh": "#!/bin/sh\n:\n",
		"pkg/a.sh":                              "#!/bin/sh\n:\n",
	})
	fake := newFake(t, json1(comment("pkg/gen.sh", 2, 1, 2086, "info", "Double quote")), "", 1)

	_, report := invoke(t, fake, "--context", "bazel-out/k8-fastbuild/bin/pkg/gen.sh", "pkg/a.sh")

	assert.Equal(t, []string{"./.editorconfig", "./pkg/a.sh", "./pkg/gen.sh"}, fake.lines("files"))
	assert.Empty(t, report.results(), "a generated context file is never reported")
}

func TestAGeneratedFileCanBeChecked(t *testing.T) {
	workspace(t, map[string]string{"bazel-out/k8-fastbuild/bin/pkg/gen.sh": "#!/bin/sh\n:\n"})
	fake := newFake(t, json1(comment("pkg/gen.sh", 2, 1, 2086, "info", "Double quote")), "", 1)

	_, report := invoke(t, fake, "bazel-out/k8-fastbuild/bin/pkg/gen.sh")

	assert.Equal(t, []string{"pkg/gen.sh:2:1:SC2086"}, report.wheres())
}

func TestTwoCheckedFilesWithTheSameBaseNameKeepTheirOwnFindings(t *testing.T) {
	workspace(t, map[string]string{"one/run.sh": ":\n", "two/run.sh": ":\n"})
	fake := newFake(t, json1(
		comment("two/run.sh", 1, 1, 2148, "error", "shebang"),
		comment("one/run.sh", 1, 1, 2148, "error", "shebang")), "", 1)

	_, report := invoke(t, fake, "one/run.sh", "two/run.sh")

	assert.Equal(t, []string{"one/run.sh:1:1:SC2148", "two/run.sh:1:1:SC2148"}, report.wheres())
}

func TestPathsWithSpacesAndNonASCIILettersSurvive(t *testing.T) {
	name := "pkg/mi carpeta/configuración ñ.sh"
	workspace(t, map[string]string{name: ":\n"})
	fake := newFake(t, json1(comment(name, 1, 1, 2148, "error", "shebang")), "", 1)

	_, report := invoke(t, fake, name)

	assert.Equal(t, []string{name + ":1:1:SC2148"}, report.wheres())
	assert.Contains(t, fake.lines("files"), "./"+name)
}

func TestACheckedFileWinsOverTheSamePathAsContext(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, json1(comment("pkg/a.sh", 1, 1, 2148, "error", "shebang")), "", 1)

	_, report := invoke(t, fake, "--context", "pkg/a.sh", "pkg/a.sh")

	assert.Equal(t, []string{"pkg/a.sh:1:1:SC2148"}, report.wheres())
	assert.Equal(t, []string{"--format=json1", "--source-path=SCRIPTDIR", "--source-path=.", "--norc", "--", "pkg/a.sh"},
		fake.lines("args"))
}

func TestAnUnreadableFileFailsTheRunNamingIt(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, json1(), "", 0)

	code, report := invoke(t, fake, "pkg/a.sh", "pkg/missing.sh")

	assert.Equal(t, 0, code)
	assert.False(t, report.successful())
	assert.Contains(t, strings.Join(report.notes(), "\n"), "pkg/missing.sh")
	assert.False(t, fake.ran())
}

func TestAPathThatLeavesTheWorkspaceFailsTheRun(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, json1(), "", 0)

	code, report := invoke(t, fake, "../escape.sh")

	assert.Equal(t, 0, code)
	assert.False(t, report.successful())
	assert.Contains(t, strings.Join(report.notes(), "\n"), "../escape.sh")
	assert.False(t, fake.ran())
}

func TestExitCodesZeroAndOneAreNormal(t *testing.T) {
	for _, exitCode := range []int{0, 1} {
		workspace(t, cleanScript)
		fake := newFake(t, json1(comment("pkg/a.sh", 1, 1, 2148, "error", "shebang")), "", exitCode)

		code, report := invoke(t, fake, "pkg/a.sh")

		assert.Equal(t, 0, code)
		assert.True(t, report.successful())
		assert.Len(t, report.results(), 1)
	}
}

func TestAnyOtherExitCodeFailsTheRunWithStderr(t *testing.T) {
	for _, exitCode := range []int{2, 3, 4, 127} {
		workspace(t, cleanScript)
		fake := newFake(t, json1(), "pkg/a.sh: openBinaryFile: does not exist", exitCode)

		code, report := invoke(t, fake, "pkg/a.sh")

		assert.Equal(t, 0, code)
		assert.False(t, report.successful())
		assert.Empty(t, report.results())
		assert.Contains(t, strings.Join(report.notes(), "\n"), "openBinaryFile: does not exist")
	}
}

func TestAShellCheckThatCannotStartFailsTheRun(t *testing.T) {
	workspace(t, cleanScript)

	code := Main([]string{"--shellcheck", "nowhere/shellcheck", "--out", outputPath, "pkg/a.sh"})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(outputPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
	assert.Contains(t, string(data), "failed to run")
}

func TestOutputThatIsNotJSONFailsTheRunWithStderr(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, "not json", "something broke", 0)

	code, report := invoke(t, fake, "pkg/a.sh")

	assert.Equal(t, 0, code)
	assert.False(t, report.successful())
	assert.Contains(t, strings.Join(report.notes(), "\n"), "something broke")
}

func TestAMisspeltConfigurationFailsTheRunNamingTheLine(t *testing.T) {
	workspace(t, map[string]string{"pkg/a.sh": ":\n", ".shellcheckrc": "shell=bash\nbogus=1\n"})
	fake := newFake(t, json1(
		comment(".shellcheckrc", 2, 1, 1107, "warning", "This directive is unknown. It will be ignored."),
		comment("pkg/a.sh", 1, 1, 2148, "error", "shebang")), "", 1)

	code, report := invoke(t, fake, "--config", ".shellcheckrc", "pkg/a.sh")

	assert.Equal(t, 0, code)
	assert.False(t, report.successful())
	assert.Empty(t, report.results())
	assert.Contains(t, strings.Join(report.notes(), "\n"), ".shellcheckrc:2: This directive is unknown")
}

func TestFindingsInContextFilesAndUnknownFilesAreNotThisTargetsFindings(t *testing.T) {
	workspace(t, map[string]string{"pkg/a.sh": ":\n", "lib/ctx.sh": ":\n"})
	fake := newFake(t, json1(
		comment("lib/ctx.sh", 1, 1, 2148, "error", "shebang"),
		comment("elsewhere.sh", 1, 1, 2148, "error", "shebang"),
		comment("pkg/a.sh", 1, 1, 2148, "error", "shebang")), "", 1)

	_, report := invoke(t, fake, "--context", "lib/ctx.sh", "pkg/a.sh")

	assert.Equal(t, []string{"pkg/a.sh:1:1:SC2148"}, report.wheres())
}

func TestShellCheckLevelsBecomeSARIFLevels(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, json1(
		comment("pkg/a.sh", 1, 1, 1001, "error", "e"),
		comment("pkg/a.sh", 2, 1, 1002, "warning", "w"),
		comment("pkg/a.sh", 3, 1, 1003, "info", "i"),
		comment("pkg/a.sh", 4, 1, 1004, "style", "s"),
		comment("pkg/a.sh", 5, 1, 1005, "mystery", "m")), "", 1)

	_, report := invoke(t, fake, "pkg/a.sh")

	var levels []string
	for _, result := range report.results() {
		levels = append(levels, result.Level)
	}
	assert.Equal(t, []string{"error", "warning", "note", "note", "warning"}, levels)
}

func TestResultsAreOrderedByPathLineColumnAndCode(t *testing.T) {
	workspace(t, map[string]string{"a.sh": ":\n", "b.sh": ":\n"})
	fake := newFake(t, json1(
		comment("b.sh", 1, 1, 2000, "info", "m"),
		comment("a.sh", 2, 1, 2000, "info", "m"),
		comment("a.sh", 1, 5, 2000, "info", "m"),
		comment("a.sh", 1, 1, 2100, "info", "m"),
		comment("a.sh", 1, 1, 2000, "info", "m")), "", 1)

	_, report := invoke(t, fake, "b.sh", "a.sh")

	assert.Equal(t, []string{
		"a.sh:1:1:SC2000", "a.sh:1:1:SC2100", "a.sh:1:5:SC2000", "a.sh:2:1:SC2000", "b.sh:1:1:SC2000",
	}, report.wheres())
}

func TestEachRuleIsListedOnceWithItsWikiPage(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, json1(
		comment("pkg/a.sh", 1, 1, 2086, "info", "m"),
		comment("pkg/a.sh", 2, 1, 2086, "info", "m"),
		comment("pkg/a.sh", 3, 1, 2034, "warning", "m")), "", 1)

	_, report := invoke(t, fake, "pkg/a.sh")

	rules := report.Runs[0].Tool.Driver.Rules
	require.Len(t, rules, 2)
	assert.Equal(t, "SC2086", rules[0].ID)
	assert.Equal(t, "https://www.shellcheck.net/wiki/SC2086", rules[0].HelpURI)
	assert.Equal(t, "SC2034", rules[1].ID)
}

func TestTheRegionKeepsStartAndEndOfTheFinding(t *testing.T) {
	workspace(t, cleanScript)
	fake := newFake(t, `{"comments":[{"file":"pkg/a.sh","line":3,"endLine":4,"column":5,"endColumn":9,"level":"info","code":2086,"message":"Double quote to prevent globbing."}]}`, "", 1)

	_, report := invoke(t, fake, "pkg/a.sh")

	result := report.results()[0]
	region := result.Locations[0].PhysicalLocation.Region
	assert.Equal(t, [4]int{3, 5, 4, 9}, [4]int{region.StartLine, region.StartColumn, region.EndLine, region.EndColumn})
	assert.Equal(t, "Double quote to prevent globbing.", result.Message.Text)
	assert.Equal(t, "SC2086", result.RuleID)
}

func TestFilesShellCheckCouldNotAnalyseAreFindingsAndMakeTheRunDegraded(t *testing.T) {
	for _, code := range []int{1070, 1071, 1072, 1088, 1089} {
		workspace(t, map[string]string{"pkg/a.sh": ":\n", "pkg/b.sh": ":\n"})
		fake := newFake(t, json1(
			comment("pkg/b.sh", 7, 1, code, "error", "stopped here"),
			comment("pkg/b.sh", 9, 1, code, "error", "and here"),
			comment("pkg/a.sh", 3, 1, code, "error", "first one")), "", 1)

		_, report := invoke(t, fake, "pkg/a.sh", "pkg/b.sh")

		assert.True(t, report.successful(), code)
		assert.Len(t, report.results(), 3, code)
		require.Len(t, report.notes(), 1, code)
		assert.Contains(t, report.notes()[0], "2 file(s)", code)
		assert.Contains(t, report.notes()[0], "pkg/a.sh:3: first one", code)
		assert.Contains(t, report.notes()[0], "results are incomplete", code)
	}
}

func TestOrdinaryFindingsAndContextParseErrorsDoNotDegradeTheRun(t *testing.T) {
	workspace(t, map[string]string{"pkg/a.sh": ":\n", "lib/ctx.sh": ":\n"})
	fake := newFake(t, json1(
		comment("pkg/a.sh", 1, 1, 1073, "error", "Couldn't parse this if expression."),
		comment("lib/ctx.sh", 1, 1, 1072, "error", "Unexpected token")), "", 1)

	_, report := invoke(t, fake, "--context", "lib/ctx.sh", "pkg/a.sh")

	assert.True(t, report.successful())
	assert.Empty(t, report.notes())
	assert.Len(t, report.results(), 1)
}

func TestUnusedVariablesUsedByAnotherFileOfTheRunAreNotReported(t *testing.T) {
	workspace(t, map[string]string{
		"pkg/lib.sh": "SHARED=1\nLONELY=2\n",
		"pkg/use.sh": "echo \"${SHARED}\"\n",
	})
	fake := newFake(t, json1(
		comment("pkg/lib.sh", 1, 1, 2034, "warning", "SHARED appears unused. Verify use (or export if used externally)."),
		comment("pkg/lib.sh", 2, 1, 2034, "warning", "LONELY appears unused. Verify use (or export if used externally).")), "", 1)

	_, report := invoke(t, fake, "pkg/lib.sh", "pkg/use.sh")

	assert.Equal(t, []string{"pkg/lib.sh:2:1:SC2034"}, report.wheres())
}

func TestUnusedVariablesUsedOnlyByAContextFileAreNotReported(t *testing.T) {
	workspace(t, map[string]string{"pkg/lib.sh": "SHARED=1\n", "other/use.sh": "echo $SHARED\n"})
	fake := newFake(t, json1(
		comment("pkg/lib.sh", 1, 1, 2034, "warning", "SHARED appears unused. Verify use (or export if used externally).")), "", 1)

	_, report := invoke(t, fake, "--context", "other/use.sh", "pkg/lib.sh")

	assert.Empty(t, report.results())
}

func TestASourcedByOthersLibraryNeverReportsUnusedVariables(t *testing.T) {
	workspace(t, map[string]string{"pkg/lib.sh": "SHARED=1\n"})
	fake := newFake(t, json1(
		comment("pkg/lib.sh", 1, 1, 2034, "warning", "SHARED appears unused. Verify use (or export if used externally)."),
		comment("pkg/lib.sh", 1, 1, 2148, "error", "shebang")), "", 1)

	_, report := invoke(t, fake, "--sourced-by-others", "pkg/lib.sh")

	assert.Equal(t, []string{"pkg/lib.sh:1:1:SC2148"}, report.wheres())
}

func TestASandboxThatCannotBeCreatedFailsTheRun(t *testing.T) {
	workspace(t, cleanScript)
	t.Setenv("TMPDIR", "/nowhere/at/all")
	fake := newFake(t, json1(), "", 0)

	code, report := invoke(t, fake, "pkg/a.sh")

	assert.Equal(t, 0, code)
	assert.False(t, report.successful())
	assert.Contains(t, strings.Join(report.notes(), "\n"), "create sandbox")
	assert.False(t, fake.ran())
}

func TestTwoFilesThatCannotShareATreeFailTheRun(t *testing.T) {
	workspace(t, map[string]string{"pkg": "a file\n", "bazel-out/k8-fastbuild/bin/pkg/b.sh": ":\n"})
	fake := newFake(t, json1(), "", 0)

	code, report := invoke(t, fake, "pkg", "bazel-out/k8-fastbuild/bin/pkg/b.sh")

	assert.Equal(t, 0, code)
	assert.False(t, report.successful())
	assert.Contains(t, strings.Join(report.notes(), "\n"), "stage")
	assert.False(t, fake.ran())
}

func TestAFileNamedLikeAFlagIsACheckedFileAfterTheTerminator(t *testing.T) {
	workspace(t, map[string]string{"--shellcheck=x.sh": ":\n"})
	fake := newFake(t, json1(comment("--shellcheck=x.sh", 1, 1, 2148, "error", "shebang")), "", 1)

	code, report := invoke(t, fake, "--", "--shellcheck=x.sh")

	assert.Equal(t, 0, code)
	assert.Equal(t, []string{"--shellcheck=x.sh:1:1:SC2148"}, report.wheres())
	assert.Equal(t, []string{
		"--format=json1", "--source-path=SCRIPTDIR", "--source-path=.", "--norc", "--", "--shellcheck=x.sh",
	}, fake.lines("args"))
}

func TestARepeatedConfigurationProblemIsReportedOnce(t *testing.T) {
	workspace(t, map[string]string{"a.sh": ":\n", "b.sh": ":\n", ".shellcheckrc": "bogus=1\nother=2\n"})
	unknown := comment(".shellcheckrc", 1, 1, 1107, "warning", "This directive is unknown. It will be ignored.")
	second := comment(".shellcheckrc", 2, 1, 1107, "warning", "This directive is unknown. It will be ignored.")
	fake := newFake(t, json1(unknown, unknown, second, unknown, second), "", 1)

	_, report := invoke(t, fake, "--config", ".shellcheckrc", "a.sh", "b.sh")

	require.Len(t, report.notes(), 1)
	note := report.notes()[0]
	assert.Equal(t, 1, strings.Count(note, ".shellcheckrc:1:"), note)
	assert.Equal(t, 1, strings.Count(note, ".shellcheckrc:2:"), note)
	assert.Less(t, strings.Index(note, ".shellcheckrc:1:"), strings.Index(note, ".shellcheckrc:2:"))
}
