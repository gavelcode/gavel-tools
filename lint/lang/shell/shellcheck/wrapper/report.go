package wrapper

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	toolName    = "shellcheck"
	helpBase    = "https://www.shellcheck.net/wiki/"
	sarifSchema = "https://json.schemastore.org/sarif-2.1.0.json"
)

var levels = map[string]string{"error": "error", "warning": "warning", "info": "note", "style": "note"}

var incompleteCodes = []int{1070, 1071, 1072, 1088, 1089}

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
	ID      string `json:"id"`
	HelpURI string `json:"helpUri"`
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
		Region sarifRegion `json:"region"`
	} `json:"physicalLocation"`
}

type sarifRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn"`
	EndLine     int `json:"endLine"`
	EndColumn   int `json:"endColumn"`
}

func sortFindings(findings []finding) {
	slices.SortFunc(findings, func(left, right finding) int {
		return cmp.Or(
			cmp.Compare(left.File, right.File),
			cmp.Compare(left.Line, right.Line),
			cmp.Compare(left.Column, right.Column),
			cmp.Compare(left.Code, right.Code),
		)
	})
}

func invocationFor(findings []finding) sarif.Invocation {
	files := map[string]bool{}
	var first *finding
	for index, item := range findings {
		if slices.Contains(incompleteCodes, item.Code) {
			files[item.File] = true
			if first == nil {
				first = &findings[index]
			}
		}
	}
	if first == nil {
		return sarif.Successful()
	}
	return sarif.Degraded(fmt.Sprintf(
		"%d file(s) could not be analysed by shellcheck (parsing stopped or unsupported shell); results are incomplete. First: %s:%d: %s",
		len(files), first.File, first.Line, first.Message))
}

func render(findings []finding, invocation sarif.Invocation) []byte {
	document := sarifRun{
		Tool:        sarifTool{Driver: sarifDriver{Name: toolName, Rules: []sarifRule{}}},
		Results:     []sarifResult{},
		Invocations: []sarif.Invocation{invocation},
	}
	listed := map[int]bool{}
	for _, item := range findings {
		if !listed[item.Code] {
			listed[item.Code] = true
			document.Tool.Driver.Rules = append(document.Tool.Driver.Rules, sarifRule{ID: ruleID(item.Code), HelpURI: helpBase + ruleID(item.Code)})
		}
		document.Results = append(document.Results, toResult(item))
	}
	data, _ := json.MarshalIndent(sarifLog{Schema: sarifSchema, Version: "2.1.0", Runs: []sarifRun{document}}, "", "  ")
	return append(data, '\n')
}

func ruleID(code int) string { return fmt.Sprintf("SC%d", code) }

func toResult(origin finding) sarifResult {
	var location sarifLocation
	location.PhysicalLocation.ArtifactLocation.URI = origin.File
	location.PhysicalLocation.Region = sarifRegion{
		StartLine: origin.Line, StartColumn: origin.Column, EndLine: origin.EndLine, EndColumn: origin.EndColumn,
	}
	level, known := levels[origin.Level]
	if !known {
		level = "warning"
	}
	return sarifResult{
		RuleID:    ruleID(origin.Code),
		Level:     level,
		Message:   sarif.Message{Text: origin.Message},
		Locations: []sarifLocation{location},
	}
}
