package errorprone_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type report struct {
	Runs []struct {
		Invocations []struct {
			ExecutionSuccessful        bool `json:"executionSuccessful"`
			ToolExecutionNotifications []struct {
				Message struct {
					Text string `json:"text"`
				} `json:"message"`
			} `json:"toolExecutionNotifications"`
		} `json:"invocations"`
		Results []struct {
			RuleID  string `json:"ruleId"`
			Message struct {
				Text string `json:"text"`
			} `json:"message"`
		} `json:"results"`
	} `json:"runs"`
}

func reports(t *testing.T) map[string]report {
	t.Helper()
	found := map[string]report{}
	for _, path := range strings.Fields(strings.Join(os.Args[1:], " ")) {
		if !strings.HasSuffix(path, ".errorprone.sarif") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"), path))
		require.NoError(t, err)
		var parsed report
		require.NoError(t, json.Unmarshal(data, &parsed))
		found[filepath.Base(path)] = parsed
	}
	return found
}

func reportOf(t *testing.T, target string) report {
	t.Helper()
	parsed, present := reports(t)["examples_errorprone_"+target+".errorprone.sarif"]
	require.True(t, present, target)
	require.Len(t, parsed.Runs, 1)
	return parsed
}

func assertComplete(t *testing.T, parsed report) {
	t.Helper()
	require.Len(t, parsed.Runs[0].Invocations, 1)
	invocation := parsed.Runs[0].Invocations[0]
	assert.True(t, invocation.ExecutionSuccessful)
	for _, note := range invocation.ToolExecutionNotifications {
		assert.Empty(t, note.Message.Text)
	}
}

func TestAProcessorOfThePluginsAttributeGeneratesTheClassTheCodeUses(t *testing.T) {
	parsed := reportOf(t, "with_plugins")

	assertComplete(t, parsed)
	assert.Empty(t, parsed.Runs[0].Results)
}

func TestAProcessorExportedByADependencyGeneratesTheClassTheCodeUses(t *testing.T) {
	parsed := reportOf(t, "with_exported_plugins")

	assertComplete(t, parsed)
	assert.Empty(t, parsed.Runs[0].Results)
}

func TestLombokChangesTheTreeWithoutMakingTheRunIncomplete(t *testing.T) {
	parsed := reportOf(t, "with_lombok")

	assertComplete(t, parsed)
	assert.Empty(t, parsed.Runs[0].Results)
}

func TestARealProblemInAFileThatUsesAProcessorIsStillFound(t *testing.T) {
	parsed := reportOf(t, "with_plugin_and_finding")

	assertComplete(t, parsed)
	require.Len(t, parsed.Runs[0].Results, 1)
	assert.Equal(t, "ReferenceEquality", parsed.Runs[0].Results[0].RuleID)
}

func TestSourcesInASrcjarAreVisibleToTheFilesThatUseThem(t *testing.T) {
	parsed := reportOf(t, "with_srcjar")

	assertComplete(t, parsed)
	assert.Empty(t, parsed.Runs[0].Results)
}
