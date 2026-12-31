package wrapper

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	exitCodeMisuse = 2
	dirPermission  = 0o755
)

func Main(arguments []string) int {
	flags := flag.NewFlagSet("ruff", flag.ExitOnError)
	ruffPath := flags.String("ruff", "", "Path to the pinned Ruff executable")
	outputPath := flags.String("out", "", "SARIF output path")
	_ = flags.Parse(arguments)

	if *outputPath == "" {
		fmt.Fprintln(os.Stderr, "missing --out")
		return exitCodeMisuse
	}
	files := flags.Args()
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "missing Python source files")
		return exitCodeMisuse
	}

	if err := run(*ruffPath, *outputPath, files); err != nil {
		fmt.Fprintf(os.Stderr, "run ruff: %v\n", err)
		return 1
	}
	return 0
}

func run(ruffPath, outputPath string, files []string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), dirPermission); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	if ruffPath == "" {
		bin, err := exec.LookPath("ruff")
		if err != nil {
			return errors.New("ruff not found in PATH and --ruff was not provided")
		}
		ruffPath = bin
	}
	ruffPath = resolveBazelExternal(ruffPath)

	arguments := buildArgs(outputPath, files)
	cmd := exec.Command(ruffPath, arguments...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		return sarif.WriteFailed(outputPath, "ruff", fmt.Sprintf("ruff failed to run: %v", err))
	}
	return finalize(outputPath, files)
}

const syntaxErrorRuleID = "invalid-syntax"

func finalize(outputPath string, files []string) error {
	return sarif.Amend(outputPath, func(runEntry map[string]any) {
		syntax := collectSyntaxErrors(runEntry)
		if _, exists := runEntry["invocations"]; !exists {
			runEntry["invocations"] = []any{invocationFor(syntax, notUTF8(files))}
		}
	})
}

type syntaxErrors struct {
	files int
	first string
}

func collectSyntaxErrors(runEntry map[string]any) syntaxErrors {
	var found syntaxErrors
	filesSeen := map[string]bool{}
	results, _ := runEntry["results"].([]any)
	for _, entry := range results {
		result, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		ruleID, _ := result["ruleId"].(string)
		if ruleID == "" {
			ruleID = syntaxErrorRuleID
			result["ruleId"] = ruleID
		}
		if ruleID != syntaxErrorRuleID {
			continue
		}
		fileURI, line := locationOf(result)
		if found.first == "" {
			content, _ := result["message"].(map[string]any)
			message, _ := content["text"].(string)
			found.first = fmt.Sprintf("%s:%d: %s", fileURI, line, message)
		}
		if !filesSeen[fileURI] {
			filesSeen[fileURI] = true
			found.files++
		}
	}
	return found
}

func locationOf(result map[string]any) (string, int) {
	locations, _ := result["locations"].([]any)
	if len(locations) == 0 {
		return "", 0
	}
	location, _ := locations[0].(map[string]any)
	physical, _ := location["physicalLocation"].(map[string]any)
	artifact, _ := physical["artifactLocation"].(map[string]any)
	region, _ := physical["region"].(map[string]any)
	uri, _ := artifact["uri"].(string)
	line, _ := region["startLine"].(float64)
	return uri, int(line)
}

func notUTF8(files []string) []string {
	var unread []string
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil || !utf8.Valid(content) {
			unread = append(unread, file)
		}
	}
	return unread
}

func invocationFor(syntax syntaxErrors, unread []string) sarif.Invocation {
	var notes []string
	if syntax.files > 0 {
		notes = append(notes, fmt.Sprintf(
			"%d file(s) have a syntax error, so ruff could not analyse them; results are incomplete. First: %s",
			syntax.files, syntax.first))
	}
	if len(unread) > 0 {
		notes = append(notes, fmt.Sprintf(
			"%d file(s) cannot be read as UTF-8, so ruff did not analyse them; results are incomplete. First: %s",
			len(unread), unread[0]))
	}
	if len(notes) == 0 {
		return sarif.Successful()
	}
	return sarif.Degraded(notes...)
}

func buildArgs(outputPath string, files []string) []string {
	arguments := []string{
		"check",
		"--output-format=sarif",
		"--no-fix",
		"--exit-zero",
		"--output-file=" + outputPath,
	}
	return append(arguments, files...)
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
