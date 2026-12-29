package converter

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	severityError  = 2
	levelError     = "error"
	levelWarning   = "warning"
	driverName     = "eslint"
	fallbackRuleID = "eslint"
)

func Convert(input []byte) ([]byte, error) {
	var files []eslintFile
	if err := json.Unmarshal(input, &files); err != nil {
		return nil, fmt.Errorf("parse eslint json: %w", err)
	}
	report := toSARIF(files)
	report.Runs[0].Invocations = []sarif.Invocation{invocation(files)}
	return json.MarshalIndent(report, "", "  ")
}

type eslintFile struct {
	FilePath string          `json:"filePath"`
	Messages []eslintMessage `json:"messages"`
}

type eslintMessage struct {
	RuleID    string `json:"ruleId"`
	Fatal     bool   `json:"fatal"`
	Severity  int    `json:"severity"`
	Message   string `json:"message"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndLine   int    `json:"endLine"`
	EndColumn int    `json:"endColumn"`
}

type sarifReport struct {
	Version string     `json:"version"`
	Schema  string     `json:"$schema"`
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
	Message   sarifMessage    `json:"message"`
	Locations []sarifLocation `json:"locations"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifact `json:"artifactLocation"`
	Region           sarifRegion   `json:"region"`
}

type sarifArtifact struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn"`
	EndLine     int `json:"endLine"`
	EndColumn   int `json:"endColumn"`
}

func invocation(files []eslintFile) sarif.Invocation {
	unparsed := 0
	first := ""
	for _, fileResult := range files {
		for _, lintMessage := range fileResult.Messages {
			if !lintMessage.Fatal {
				continue
			}
			if unparsed == 0 {
				first = fmt.Sprintf("%s:%d: %s", toURI(fileResult.FilePath), lintMessage.Line, lintMessage.Message)
			}
			unparsed++
			break
		}
	}
	if unparsed == 0 {
		return sarif.Successful()
	}
	return sarif.Degraded(fmt.Sprintf(
		"%d file(s) could not be parsed, so ESLint did not analyse them; results are incomplete. First: %s",
		unparsed, first))
}

func toSARIF(files []eslintFile) sarifReport {
	ruleSet := make(map[string]bool)
	rules := []sarifRule{}
	results := []sarifResult{}

	for _, fileResult := range files {
		for _, lintMessage := range fileResult.Messages {
			ruleID := lintMessage.RuleID
			if ruleID == "" {
				ruleID = fallbackRuleID
			}
			if !ruleSet[ruleID] {
				ruleSet[ruleID] = true
				rules = append(rules, sarifRule{ID: ruleID})
			}
			results = append(results, sarifResult{
				RuleID:  ruleID,
				Level:   level(lintMessage.Severity),
				Message: sarifMessage{Text: lintMessage.Message},
				Locations: []sarifLocation{{
					PhysicalLocation: sarifPhysicalLocation{
						ArtifactLocation: sarifArtifact{URI: toURI(fileResult.FilePath)},
						Region: sarifRegion{
							StartLine:   lintMessage.Line,
							StartColumn: lintMessage.Column,
							EndLine:     lintMessage.EndLine,
							EndColumn:   lintMessage.EndColumn,
						},
					},
				}},
			})
		}
	}

	return sarifReport{
		Version: "2.1.0",
		Schema:  "https://schemastore.azurewebsites.net/schemas/json/sarif-2.1.0.json",
		Runs: []sarifRun{{
			Tool:    sarifTool{Driver: sarifDriver{Name: driverName, Rules: rules}},
			Results: results,
		}},
	}
}

func level(severity int) string {
	if severity == severityError {
		return levelError
	}
	return levelWarning
}

func toURI(path string) string {
	return sarif.WorkspacePath(strings.ReplaceAll(path, "\\", "/"))
}
