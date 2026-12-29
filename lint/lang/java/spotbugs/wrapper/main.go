package wrapper

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

type bugCollection struct {
	Version string        `xml:"version,attr"`
	Bugs    []bugInstance `xml:"BugInstance"`
	Errors  analysisError `xml:"Errors"`
}

type analysisError struct {
	Count    int `xml:"errors,attr"`
	Messages []struct {
		Text string `xml:"ErrorMessage"`
	} `xml:"Error"`
}

type bugInstance struct {
	Type        string       `xml:"type,attr"`
	Priority    string       `xml:"priority,attr"`
	Category    string       `xml:"category,attr"`
	LongMessage string       `xml:"LongMessage"`
	Short       string       `xml:"ShortMessage"`
	SourceLine  []sourceLine `xml:"SourceLine"`
	Methods     []located    `xml:"Method"`
	Classes     []located    `xml:"Class"`
}

type located struct {
	SourceLine []sourceLine `xml:"SourceLine"`
}

type sourceLine struct {
	SourcePath string `xml:"sourcepath,attr"`
	Start      int    `xml:"start,attr"`
	End        int    `xml:"end,attr"`
}

type sarifLog struct {
	Version string     `json:"version"`
	Schema  string     `json:"$schema"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool        sarifTool          `json:"tool"`
	Results     []sarifResult      `json:"results"`
	Invocations []sarif.Invocation `json:"invocations,omitempty"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name    string      `json:"name"`
	Version string      `json:"version,omitempty"`
	Rules   []sarifRule `json:"rules,omitempty"`
}

type sarifRule struct {
	ID               string       `json:"id"`
	Name             string       `json:"name,omitempty"`
	ShortDescription sarifMessage `json:"shortDescription,omitempty"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	Level     string          `json:"level"`
	Message   sarifMessage    `json:"message"`
	Locations []sarifLocation `json:"locations,omitempty"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           sarifRegion           `json:"region,omitempty"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine int `json:"startLine,omitempty"`
	EndLine   int `json:"endLine,omitempty"`
}

const (
	missingArgCode = 2
	dirPermission  = 0o755
)

func Main(arguments []string) int {
	flags := flag.NewFlagSet("spotbugs", flag.ExitOnError)
	spotbugs := flags.String("spotbugs", "", "Path to the pinned SpotBugs executable")
	var sources stringList
	flags.Var(&sources, "src", "Workspace path of a source file of the target (repeatable)")
	auxClasspath := flags.String("auxclasspath", "", "Compile classpath of the target (colon-separated)")
	outputPath := flags.String("out", "", "SARIF output path")
	_ = flags.Parse(arguments)

	if *outputPath == "" {
		fmt.Fprintln(os.Stderr, "missing --out")
		return missingArgCode
	}
	jarFiles := flags.Args()
	if len(jarFiles) == 0 {
		fmt.Fprintln(os.Stderr, "missing jars")
		return missingArgCode
	}

	if err := run(*spotbugs, *outputPath, jarFiles, sources, *auxClasspath); err != nil {
		fmt.Fprintf(os.Stderr, "run spotbugs: %v\n", err)
		return 1
	}
	return 0
}

type stringList []string

func (list *stringList) String() string { return strings.Join(*list, ",") }

func (list *stringList) Set(value string) error {
	*list = append(*list, value)
	return nil
}

func run(spotbugs, outputPath string, jarFiles, sources []string, auxClasspath string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), dirPermission); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}
	if spotbugs == "" {
		bin, err := exec.LookPath("spotbugs")
		if err != nil {
			return errors.New("spotbugs not found in PATH and --spotbugs was not provided")
		}
		spotbugs = bin
	}
	spotbugs = resolveBazelExternal(spotbugs)

	xmlPath := outputPath + ".xml"
	defer func() { _ = os.Remove(xmlPath) }()
	arguments := []string{
		"-textui",
		"-xml:withMessages",
		"-output",
		xmlPath,
	}
	if auxClasspath != "" {
		arguments = append(arguments, "-auxclasspath", auxClasspath)
	}
	arguments = append(arguments, jarFiles...)
	cmd := exec.Command(spotbugs, arguments...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		return writeSARIF(outputPath, failedSARIF(fmt.Sprintf("SpotBugs failed to run: %v", err)))
	}

	bugReport, err := readXML(xmlPath)
	if err != nil {
		return writeSARIF(outputPath, failedSARIF(fmt.Sprintf("SpotBugs output could not be parsed: %v", err)))
	}
	return writeSARIF(outputPath, toSARIF(bugReport, sources))
}

func readXML(filePath string) (bugCollection, error) {
	body, err := os.ReadFile(filePath)
	if err != nil {
		return bugCollection{}, fmt.Errorf("read spotbugs xml: %w", err)
	}
	var bugReport bugCollection
	if err := xml.Unmarshal(body, &bugReport); err != nil {
		return bugCollection{}, fmt.Errorf("decode spotbugs xml: %w", err)
	}
	return bugReport, nil
}

func toSARIF(bugReport bugCollection, sources []string) sarifLog {
	rules := make(map[string]sarifRule)
	results := make([]sarifResult, 0, len(bugReport.Bugs))
	for _, bugInstance := range bugReport.Bugs {
		rules[bugInstance.Type] = sarifRule{
			ID:   bugInstance.Type,
			Name: bugInstance.Category,
			ShortDescription: sarifMessage{
				Text: bugInstance.Short,
			},
		}
		results = append(results, toResult(bugInstance, sources))
	}

	return sarifLog{
		Version: "2.1.0",
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Runs: []sarifRun{{
			Tool: sarifTool{
				Driver: sarifDriver{
					Name:    "SpotBugs",
					Version: bugReport.Version,
					Rules:   ruleList(rules),
				},
			},
			Results:     results,
			Invocations: []sarif.Invocation{invocationFor(bugReport.Errors)},
		}},
	}
}

func invocationFor(failures analysisError) sarif.Invocation {
	if failures.Count == 0 && len(failures.Messages) == 0 {
		return sarif.Successful()
	}
	count := failures.Count
	if count == 0 {
		count = len(failures.Messages)
	}
	note := fmt.Sprintf("SpotBugs reported %d analysis error(s); results are incomplete", count)
	if len(failures.Messages) > 0 {
		note += ". First: " + strings.TrimSpace(failures.Messages[0].Text)
	}
	return sarif.Degraded(note)
}

func failedSARIF(reason string) sarifLog {
	return sarifLog{
		Version: "2.1.0",
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Runs: []sarifRun{{
			Tool:        sarifTool{Driver: sarifDriver{Name: "SpotBugs"}},
			Results:     []sarifResult{},
			Invocations: []sarif.Invocation{sarif.Failed(reason)},
		}},
	}
}

func toResult(bugInstance bugInstance, sources []string) sarifResult {
	message := bugInstance.LongMessage
	if message == "" {
		message = bugInstance.Short
	}
	return sarifResult{
		RuleID:    bugInstance.Type,
		Level:     levelForPriority(bugInstance.Priority),
		Message:   sarifMessage{Text: message},
		Locations: locationsFor(bugInstance, sources),
	}
}

func locationsFor(instance bugInstance, sources []string) []sarifLocation {
	lineText, ok := pickLine(instance)
	if !ok {
		return nil
	}
	return []sarifLocation{{
		PhysicalLocation: sarifPhysicalLocation{
			ArtifactLocation: sarifArtifactLocation{URI: workspacePath(filepath.ToSlash(lineText.SourcePath), sources)},
			Region: sarifRegion{
				StartLine: lineText.Start,
				EndLine:   lineText.End,
			},
		},
	}}
}

func pickLine(instance bugInstance) (sourceLine, bool) {
	var candidates []sourceLine
	candidates = append(candidates, instance.SourceLine...)
	for _, method := range instance.Methods {
		candidates = append(candidates, method.SourceLine...)
	}
	for _, class := range instance.Classes {
		candidates = append(candidates, class.SourceLine...)
	}
	var withPath []sourceLine
	for _, candidate := range candidates {
		if candidate.SourcePath == "" {
			continue
		}
		if candidate.Start > 0 {
			return candidate, true
		}
		withPath = append(withPath, candidate)
	}
	if len(withPath) == 0 {
		return sourceLine{}, false
	}
	return withPath[0], true
}

func workspacePath(packagePath string, sources []string) string {
	for _, source := range sources {
		normalized := filepath.ToSlash(source)
		if normalized == packagePath || strings.HasSuffix(normalized, "/"+packagePath) {
			return normalized
		}
	}
	return packagePath
}

func levelForPriority(priority string) string {
	switch priority {
	case "1":
		return "error"
	case "2":
		return "warning"
	default:
		return "note"
	}
}

func ruleList(rules map[string]sarifRule) []sarifRule {
	outputPath := make([]sarifRule, 0, len(rules))
	for _, rule := range rules {
		outputPath = append(outputPath, rule)
	}
	return outputPath
}

func writeSARIF(filePath string, sarifDoc sarifLog) (err error) {
	sarifFile, createErr := os.Create(filePath)
	if createErr != nil {
		return fmt.Errorf("create sarif: %w", createErr)
	}
	defer func() {
		if closeErr := sarifFile.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	encoder := json.NewEncoder(sarifFile)
	encoder.SetIndent("", "  ")
	if encodeErr := encoder.Encode(sarifDoc); encodeErr != nil {
		return fmt.Errorf("encode sarif: %w", encodeErr)
	}
	return nil
}

func resolveBazelExternal(filePath string) string {
	if _, err := os.Stat(filePath); err == nil {
		return filePath
	}
	if suffix, ok := strings.CutPrefix(filePath, "external/"); ok {
		alternate := filepath.Join("..", "..", filePath)
		if _, err := os.Stat(alternate); err == nil {
			return alternate
		}
		matches, err := filepath.Glob(filepath.Join("..", "..", "external", "*"+suffix))
		if err == nil && len(matches) > 0 {
			return matches[0]
		}
	}
	return filePath
}
