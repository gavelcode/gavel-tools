package dddcheck_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
	"github.com/gavelcode/gavel-tools/lint/sarif"
)

type renderedReport struct {
	Version string `json:"version"`
	Runs    []struct {
		Tool struct {
			Driver struct {
				Name  string `json:"name"`
				Rules []struct {
					ID string `json:"id"`
				} `json:"rules"`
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
						StartLine int `json:"startLine"`
					} `json:"region"`
				} `json:"physicalLocation"`
			} `json:"locations"`
		} `json:"results"`
		Invocations []struct {
			ExecutionSuccessful bool `json:"executionSuccessful"`
		} `json:"invocations"`
	} `json:"runs"`
}

func render(t *testing.T, findings []dddcheck.Finding, invocation sarif.Invocation) (renderedReport, []byte) {
	t.Helper()
	data := dddcheck.RenderSARIF(findings, invocation)
	var report renderedReport
	require.NoError(t, json.Unmarshal(data, &report))
	return report, data
}

func TestRenderSARIFCarriesRuleLocationAndMessage(t *testing.T) {
	findings := []dddcheck.Finding{
		{Rule: "D2-public-field", Path: "core/domain/model/plate.go", Line: 7, Symbol: "Plate", Message: "fields must be private"},
		{Rule: "D2-public-field", Path: "core/domain/model/seal.go", Line: 3, Symbol: "Seal", Message: "fields must be private"},
	}

	report, data := render(t, findings, sarif.Successful())

	require.Len(t, report.Runs, 1)
	run := report.Runs[0]
	assert.Equal(t, "2.1.0", report.Version)
	assert.Equal(t, "dddcheck", run.Tool.Driver.Name)
	require.Len(t, run.Tool.Driver.Rules, 1)
	assert.Equal(t, "D2-public-field", run.Tool.Driver.Rules[0].ID)
	require.Len(t, run.Results, 2)
	assert.Equal(t, "D2-public-field", run.Results[0].RuleID)
	assert.Equal(t, "error", run.Results[0].Level)
	assert.Equal(t, "Plate: fields must be private", run.Results[0].Message.Text)
	location := run.Results[0].Locations[0].PhysicalLocation
	assert.Equal(t, "core/domain/model/plate.go", location.ArtifactLocation.URI)
	assert.Equal(t, 7, location.Region.StartLine)
	assert.True(t, run.Invocations[0].ExecutionSuccessful)
	assert.Empty(t, sarif.ValidateBridge(data))
}

func TestRenderSARIFWithoutFindingsHasEmptyResults(t *testing.T) {
	_, data := render(t, nil, sarif.Successful())

	assert.Contains(t, string(data), `"results": []`)
	assert.Empty(t, sarif.ValidateBridge(data))
}

func TestRenderSARIFRecordsAFailedInvocation(t *testing.T) {
	report, data := render(t, nil, sarif.Failed("could not analyze x.go"))

	assert.False(t, report.Runs[0].Invocations[0].ExecutionSuccessful)
	assert.Contains(t, string(data), "could not analyze x.go")
}
