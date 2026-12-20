package nocomments

import (
	"encoding/json"
	"fmt"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	toolName    = "nocomments"
	sarifSchema = "https://json.schemastore.org/sarif-2.1.0.json"
	sarifLevel  = "error"
)

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool        sarifTool          `json:"tool"`
	Results     []sarifResult      `json:"results"`
	Invocations []sarif.Invocation `json:"invocations"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name  string      `json:"name"`
	Rules []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID string `json:"id"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	Level     string          `json:"level"`
	Message   sarif.Message   `json:"message"`
	Locations []sarifLocation `json:"locations"`
}

type sarifLocation struct {
	PhysicalLocation struct {
		ArtifactLocation struct {
			URI string `json:"uri"`
		} `json:"artifactLocation"`
		Region struct {
			StartLine   int `json:"startLine"`
			StartColumn int `json:"startColumn"`
		} `json:"region"`
	} `json:"physicalLocation"`
}

func RenderSARIF(violations []Violation, invocation sarif.Invocation) ([]byte, error) {
	report := sarifRun{
		Tool:        sarifTool{Driver: sarifDriver{Name: toolName, Rules: []sarifRule{}}},
		Results:     []sarifResult{},
		Invocations: []sarif.Invocation{invocation},
	}
	seen := map[string]bool{}
	for _, violation := range violations {
		if !seen[violation.Rule] {
			seen[violation.Rule] = true
			report.Tool.Driver.Rules = append(report.Tool.Driver.Rules, sarifRule{ID: violation.Rule})
		}
		report.Results = append(report.Results, toResult(violation))
	}
	data, err := json.MarshalIndent(sarifLog{Schema: sarifSchema, Version: "2.1.0", Runs: []sarifRun{report}}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal SARIF: %w", err)
	}
	return append(data, '\n'), nil
}

func toResult(violation Violation) sarifResult {
	var location sarifLocation
	location.PhysicalLocation.ArtifactLocation.URI = violation.Path
	location.PhysicalLocation.Region.StartLine = violation.Line
	location.PhysicalLocation.Region.StartColumn = violation.Column
	return sarifResult{
		RuleID:    violation.Rule,
		Level:     sarifLevel,
		Message:   sarif.Message{Text: violation.Message},
		Locations: []sarifLocation{location},
	}
}
