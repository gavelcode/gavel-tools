package dddcheck

import (
	"encoding/json"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	toolName    = "dddcheck"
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
			StartLine int `json:"startLine"`
		} `json:"region"`
	} `json:"physicalLocation"`
}

func RenderSARIF(findings []Finding, invocation sarif.Invocation) []byte {
	report := sarifRun{
		Tool:        sarifTool{Driver: sarifDriver{Name: toolName, Rules: []sarifRule{}}},
		Results:     []sarifResult{},
		Invocations: []sarif.Invocation{invocation},
	}
	seen := map[string]bool{}
	for _, found := range findings {
		if !seen[found.Rule] {
			seen[found.Rule] = true
			report.Tool.Driver.Rules = append(report.Tool.Driver.Rules, sarifRule{ID: found.Rule})
		}
		report.Results = append(report.Results, toResult(found))
	}
	data, _ := json.MarshalIndent(sarifLog{Schema: sarifSchema, Version: "2.1.0", Runs: []sarifRun{report}}, "", "  ")
	return append(data, '\n')
}

func toResult(found Finding) sarifResult {
	var location sarifLocation
	location.PhysicalLocation.ArtifactLocation.URI = found.Path
	location.PhysicalLocation.Region.StartLine = found.Line
	return sarifResult{
		RuleID:    found.Rule,
		Level:     sarifLevel,
		Message:   sarif.Message{Text: found.Symbol + ": " + found.Message},
		Locations: []sarifLocation{location},
	}
}
