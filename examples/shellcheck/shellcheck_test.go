package shellcheck_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const testdata = "examples/shellcheck/testdata/"

type finding struct {
	Rule  string
	Level string
	URI   string
	Line  int
}

type invocation struct {
	Successful bool
	Notes      []string
}

func submissions(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, path := range strings.Fields(strings.Join(os.Args[1:], " ")) {
		if !strings.HasSuffix(path, ".shellcheck.sarif") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"), path))
		require.NoError(t, err)
		files[filepath.Base(path)] = data
	}
	return files
}

func submission(t *testing.T, target string) []byte {
	t.Helper()
	data := submissions(t)["examples_shellcheck_"+target+".shellcheck.sarif"]
	require.NotNil(t, data, target)
	return data
}

type document struct {
	Runs []struct {
		Results []struct {
			RuleID  string `json:"ruleId"`
			Level   string `json:"level"`
			Message struct {
				Text string `json:"text"`
			} `json:"message"`
			Locations []struct {
				PhysicalLocation struct {
					ArtifactLocation struct {
						URI string `json:"uri"`
					} `json:"artifactLocation"`
					Region struct {
						StartLine int `json:"startLine"`
					} `json:"region"`
				} `json:"physicalLocation"`
			} `json:"locations"`
		} `json:"results"`
		Invocations []struct {
			ExecutionSuccessful bool `json:"executionSuccessful"`
			Notifications       []struct {
				Message struct {
					Text string `json:"text"`
				} `json:"message"`
			} `json:"toolExecutionNotifications"`
		} `json:"invocations"`
	} `json:"runs"`
}

func decode(t *testing.T, data []byte) document {
	t.Helper()
	var parsed document
	require.NoError(t, json.Unmarshal(data, &parsed))
	return parsed
}

func findings(t *testing.T, data []byte) []finding {
	t.Helper()
	found := []finding{}
	for _, result := range decode(t, data).Runs[0].Results {
		location := result.Locations[0].PhysicalLocation
		found = append(found, finding{
			Rule: result.RuleID, Level: result.Level,
			URI: location.ArtifactLocation.URI, Line: location.Region.StartLine,
		})
	}
	return found
}

func invocationOf(t *testing.T, data []byte) invocation {
	t.Helper()
	run := decode(t, data).Runs[0].Invocations[0]
	result := invocation{Successful: run.ExecutionSuccessful}
	for _, note := range run.Notifications {
		result.Notes = append(result.Notes, note.Message.Text)
	}
	return result
}

func TestEverySubmissionConformsToBridgeContract(t *testing.T) {
	got := submissions(t)
	require.Len(t, got, 10)
	for name, data := range got {
		assert.Empty(t, sarif.ValidateBridge(data), name)
	}
}

func TestATargetWithoutShellFilesHasNoSubmission(t *testing.T) {
	assert.NotContains(t, submissions(t), "examples_shellcheck_no_shell.shellcheck.sarif")
}

func TestACleanScriptHasNoFindingsAndTheOtherOneHasThem(t *testing.T) {
	data := submission(t, "clean_and_findings")

	assert.Equal(t, []finding{
		{Rule: "SC2086", Level: "note", URI: testdata + "clean/findings.sh", Line: 3},
		{Rule: "SC2034", Level: "warning", URI: testdata + "clean/findings.sh", Line: 4},
	}, findings(t, data))
	assert.Equal(t, invocation{Successful: true}, invocationOf(t, data))
}

func TestAVariableUsedByASiblingScriptIsNotReportedButAnUnusedOneIs(t *testing.T) {
	data := submission(t, "sourcing")

	assert.Equal(t, []finding{
		{Rule: "SC2034", Level: "warning", URI: testdata + "sourcing/lib.sh", Line: 3},
	}, findings(t, data))
}

func TestALibraryReachedThroughDepsIsContextAndItsFindingsAreNotReportedTwice(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "SC2086", Level: "note", URI: testdata + "dep/app.sh", Line: 4},
	}, findings(t, submission(t, "app")))
}

func TestASourcedByOthersLibraryKeepsItsFindingsExceptUnusedVariables(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "SC2086", Level: "note", URI: testdata + "dep/lib.sh", Line: 4},
	}, findings(t, submission(t, "lib")))
}

func TestAScriptWithoutExtensionInAnShBinaryAndADataFileAreBothChecked(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "SC2086", Level: "note", URI: testdata + "data/helper.sh", Line: 2},
		{Rule: "SC2086", Level: "note", URI: testdata + "data/run", Line: 2},
	}, findings(t, submission(t, "runner")))
}

func TestASyntaxErrorIsAFindingAndMarksTheRunIncomplete(t *testing.T) {
	data := submission(t, "syntax_error")

	assert.Equal(t, []finding{
		{Rule: "SC1073", Level: "error", URI: testdata + "broken.sh", Line: 2},
		{Rule: "SC1072", Level: "error", URI: testdata + "broken.sh", Line: 2},
	}, findings(t, data))
	got := invocationOf(t, data)
	assert.True(t, got.Successful)
	require.Len(t, got.Notes, 1)
	assert.Contains(t, got.Notes[0], "results are incomplete")
	assert.Contains(t, got.Notes[0], testdata+"broken.sh:2")
}

func TestAZshScriptIsAFindingAndMarksTheRunIncomplete(t *testing.T) {
	data := submission(t, "zsh")

	assert.Equal(t, []finding{
		{Rule: "SC1071", Level: "error", URI: testdata + "zsh.sh", Line: 1},
	}, findings(t, data))
	assert.Len(t, invocationOf(t, data).Notes, 1)
}

func TestTheHostIsNotReadToFollowASource(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "SC1091", Level: "note", URI: testdata + "host.sh", Line: 2},
	}, findings(t, submission(t, "host")))
}

func TestARuleWithSingleLabelAttributesIsChecked(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "SC2086", Level: "note", URI: testdata + "shapes/single.sh", Line: 3},
	}, findings(t, submission(t, "single_label")))
}

func TestAFilePlacedDirectlyInDepsIsContext(t *testing.T) {
	data := submission(t, "single_label")

	assert.Equal(t, invocation{Successful: true}, invocationOf(t, data))
	assert.NotContains(t, string(data), "ctx.sh")
}

func TestADataDictionaryKeyedByLabelIsChecked(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "SC2086", Level: "note", URI: testdata + "shapes/keyed.sh", Line: 2},
	}, findings(t, submission(t, "keyed_data")))
}

func TestStringAndUnsetAttributesAreIgnored(t *testing.T) {
	assert.NotContains(t, submissions(t), "examples_shellcheck_unset_and_string.shellcheck.sarif")
}
