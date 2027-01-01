package converter

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

func Convert(input []byte, rootFile string, options ...Option) ([]byte, error) {
	var chosen settings
	for _, option := range options {
		option(&chosen)
	}
	parsed := parseDiagnostics(input, rootFile, newRestorer(chosen.defaults))
	parsed.notes = chosen.notes
	report := toSARIF(parsed.diagnostics, parsed.invocation())
	return json.MarshalIndent(report, "", "  ")
}

type diagnostic struct {
	RuleID    string
	Level     string
	Message   string
	FilePath  string
	StartLine int
	StartCol  int
	EndLine   int
	EndCol    int
}

type rustcMessage struct {
	MessageType string         `json:"$message_type"`
	Message     string         `json:"message"`
	Code        *rustcCode     `json:"code"`
	Level       string         `json:"level"`
	Spans       []rustcSpan    `json:"spans"`
	Children    []rustcMessage `json:"children"`
}

type rustcCode struct {
	Code string `json:"code"`
}

type rustcSpan struct {
	FileName    string            `json:"file_name"`
	LineStart   int               `json:"line_start"`
	LineEnd     int               `json:"line_end"`
	ColumnStart int               `json:"column_start"`
	ColumnEnd   int               `json:"column_end"`
	IsPrimary   bool              `json:"is_primary"`
	Text        []rustcSourceText `json:"text"`
}

type rustcSourceText struct {
	Text           string `json:"text"`
	HighlightStart int    `json:"highlight_start"`
}

type parsed struct {
	diagnostics     []diagnostic
	unreadable      int
	firstUnreadable int
	compilerErrors  int
	firstCompiler   string
	restorer        *restorer
	notes           []string
}

func (p parsed) invocation() sarif.Invocation {
	var notes []string
	if p.unreadable > 0 {
		notes = append(notes, fmt.Sprintf(
			"%d line(s) of Clippy output start as JSON but could not be read; results are incomplete. First: line %d",
			p.unreadable, p.firstUnreadable))
	}
	if p.compilerErrors > 0 {
		notes = append(notes, fmt.Sprintf(
			"the compiler reported %d error(s), so the crate was not fully analysed; results are incomplete. First: %s",
			p.compilerErrors, p.firstCompiler))
	}
	notes = append(notes, p.restorer.notes()...)
	notes = append(notes, p.notes...)
	if len(notes) == 0 {
		return sarif.Successful()
	}
	return sarif.Degraded(notes...)
}

func parseDiagnostics(data []byte, rootFile string, levels *restorer) parsed {
	result := parsed{restorer: levels}
	reader := bufio.NewReader(bytes.NewReader(data))
	for lineNumber := 1; ; lineNumber++ {
		rawLine, readErr := reader.ReadBytes('\n')
		inputLine := bytes.TrimSpace(rawLine)
		if len(inputLine) > 0 {
			result.add(inputLine, lineNumber, rootFile)
		}
		if readErr != nil {
			return result
		}
	}
}

func (p *parsed) add(inputLine []byte, lineNumber int, rootFile string) {
	parsedMessage, ok := p.decode(inputLine, lineNumber)
	if !ok {
		return
	}
	sourceSpan := primarySpan(parsedMessage.Spans)
	if isCompilerError(parsedMessage) {
		if p.compilerErrors == 0 {
			p.firstCompiler = describeCompilerError(parsedMessage, sourceSpan)
		}
		p.compilerErrors++
	}
	if entry, found := lintDiagnostic(parsedMessage, sourceSpan, rootFile); found {
		entry.Level = p.restorer.level(parsedMessage, entry.RuleID, entry.Level)
		p.diagnostics = append(p.diagnostics, entry)
	}
}

func (p *parsed) decode(inputLine []byte, lineNumber int) (rustcMessage, bool) {
	var parsedMessage rustcMessage
	if err := json.Unmarshal(inputLine, &parsedMessage); err != nil {
		if inputLine[0] == '{' {
			if p.unreadable == 0 {
				p.firstUnreadable = lineNumber
			}
			p.unreadable++
		}
		return parsedMessage, false
	}
	return parsedMessage, parsedMessage.MessageType == "diagnostic"
}

func lintDiagnostic(parsedMessage rustcMessage, sourceSpan *rustcSpan, rootFile string) (diagnostic, bool) {
	if parsedMessage.Code == nil || parsedMessage.Code.Code == "" {
		return diagnostic{}, false
	}
	if parsedMessage.Level != "warning" && parsedMessage.Level != "error" {
		return diagnostic{}, false
	}
	if sourceSpan == nil {
		if rootFile == "" {
			return diagnostic{}, false
		}
		sourceSpan = &rustcSpan{FileName: rootFile, LineStart: 1, LineEnd: 1, ColumnStart: 1, ColumnEnd: 1}
	}
	return diagnostic{
		RuleID:    parsedMessage.Code.Code,
		Level:     parsedMessage.Level,
		Message:   parsedMessage.Message,
		FilePath:  sourceSpan.FileName,
		StartLine: sourceSpan.LineStart,
		StartCol:  sourceSpan.ColumnStart,
		EndLine:   sourceSpan.LineEnd,
		EndCol:    sourceSpan.ColumnEnd,
	}, true
}

var compilerErrorCode = regexp.MustCompile(`^E\d+$`)

func isCompilerError(message rustcMessage) bool {
	if message.Level != "error" || strings.HasPrefix(message.Message, "aborting due to") {
		return false
	}
	return message.Code == nil || message.Code.Code == "" || compilerErrorCode.MatchString(message.Code.Code)
}

func describeCompilerError(message rustcMessage, sourceSpan *rustcSpan) string {
	if sourceSpan == nil {
		return message.Message
	}
	return fmt.Sprintf("%s (%s:%d)", message.Message, sourceSpan.FileName, sourceSpan.LineStart)
}

func primarySpan(spans []rustcSpan) *rustcSpan {
	for i := range spans {
		if spans[i].IsPrimary {
			return &spans[i]
		}
	}
	if len(spans) > 0 {
		return &spans[0]
	}
	return nil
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

func toSARIF(diagnostics []diagnostic, invocation sarif.Invocation) sarifReport {
	ruleSet := make(map[string]bool)
	var rules []sarifRule
	var results []sarifResult

	for _, diagnosticEntry := range diagnostics {
		if !ruleSet[diagnosticEntry.RuleID] {
			ruleSet[diagnosticEntry.RuleID] = true
			rules = append(rules, sarifRule{ID: diagnosticEntry.RuleID})
		}

		results = append(results, sarifResult{
			RuleID:  diagnosticEntry.RuleID,
			Level:   diagnosticEntry.Level,
			Message: sarifMessage{Text: diagnosticEntry.Message},
			Locations: []sarifLocation{{
				PhysicalLocation: sarifPhysicalLocation{
					ArtifactLocation: sarifArtifact{URI: toURI(diagnosticEntry.FilePath)},
					Region: sarifRegion{
						StartLine:   diagnosticEntry.StartLine,
						StartColumn: diagnosticEntry.StartCol,
						EndLine:     diagnosticEntry.EndLine,
						EndColumn:   diagnosticEntry.EndCol,
					},
				},
			}},
		})
	}

	if rules == nil {
		rules = []sarifRule{}
	}
	if results == nil {
		results = []sarifResult{}
	}

	return sarifReport{
		Version: "2.1.0",
		Schema:  "https://schemastore.azurewebsites.net/schemas/json/sarif-2.1.0.json",
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name:  "clippy",
				Rules: rules,
			}},
			Results:     results,
			Invocations: []sarif.Invocation{invocation},
		}},
	}
}

func toURI(path string) string {
	return strings.ReplaceAll(path, "\\", "/")
}
