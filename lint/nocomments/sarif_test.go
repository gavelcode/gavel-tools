package nocomments_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
	"github.com/gavelcode/gavel-tools/lint/sarif"
)

type sarifDocument struct {
	Version string `json:"version"`
	Runs    []struct {
		Tool struct {
			Driver struct {
				Name string `json:"name"`
			} `json:"driver"`
		} `json:"tool"`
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
						StartLine   int `json:"startLine"`
						StartColumn int `json:"startColumn"`
					} `json:"region"`
				} `json:"physicalLocation"`
			} `json:"locations"`
		} `json:"results"`
		Invocations []struct {
			ExecutionSuccessful bool `json:"executionSuccessful"`
		} `json:"invocations"`
	} `json:"runs"`
}

func render(t *testing.T, violations []nocomments.Violation, invocation sarif.Invocation) ([]byte, sarifDocument) {
	t.Helper()
	data, err := nocomments.RenderSARIF(violations, invocation)
	require.NoError(t, err)
	var document sarifDocument
	require.NoError(t, json.Unmarshal(data, &document))
	return data, document
}

func TestSARIFCarriesRuleLocationAndRelativePath(t *testing.T) {
	violations := nocomments.Check("pkg/a.toml", "# c\n")
	data, document := render(t, violations, sarif.Successful())

	assert.Equal(t, "2.1.0", document.Version)
	run := document.Runs[0]
	assert.Equal(t, "nocomments", run.Tool.Driver.Name)
	require.Len(t, run.Results, 1)
	result := run.Results[0]
	assert.Equal(t, "nocomments/comment", result.RuleID)
	assert.Equal(t, "error", result.Level)
	assert.Equal(t, "pkg/a.toml", result.Locations[0].PhysicalLocation.ArtifactLocation.URI)
	assert.Equal(t, 1, result.Locations[0].PhysicalLocation.Region.StartLine)
	assert.Equal(t, 1, result.Locations[0].PhysicalLocation.Region.StartColumn)
	assert.True(t, run.Invocations[0].ExecutionSuccessful)
	assert.Empty(t, sarif.ValidateBridge(data))
}

func TestSARIFWithNoViolationsStillDeclaresACompletedRun(t *testing.T) {
	data, document := render(t, nil, sarif.Successful())

	assert.Contains(t, string(data), `"results": []`)
	assert.True(t, document.Runs[0].Invocations[0].ExecutionSuccessful)
	assert.Empty(t, sarif.ValidateBridge(data))
}

func TestSARIFEscapesPaths(t *testing.T) {
	violation := nocomments.Violation{Path: "a\"b\\c.go", Line: 1, Column: 1, Rule: nocomments.CommentRule, Message: "m"}
	_, document := render(t, []nocomments.Violation{violation}, sarif.Successful())

	assert.Equal(t, "a\"b\\c.go", document.Runs[0].Results[0].Locations[0].PhysicalLocation.ArtifactLocation.URI)
}

func TestSARIFRecordsAFailedInvocation(t *testing.T) {
	data, document := render(t, nil, sarif.Failed("could not read a.go"))

	assert.False(t, document.Runs[0].Invocations[0].ExecutionSuccessful)
	assert.Contains(t, string(data), "could not read a.go")
}
