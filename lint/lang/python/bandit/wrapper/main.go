package wrapper

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	exitCodeMisuse = 2
	dirPermission  = 0o755
)

func Main(arguments []string) int {
	flags := flag.NewFlagSet("bandit", flag.ExitOnError)
	pythonFlag := flags.String("python", "", "Path to the python3 binary")
	sitePackages := flags.String("site-packages", "", "Path to Bandit site-packages directory")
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

	if err := run(*pythonFlag, *sitePackages, *outputPath, files); err != nil {
		fmt.Fprintf(os.Stderr, "run bandit: %v\n", err)
		return 1
	}
	return 0
}

func run(pythonPath, sitePackages, outputPath string, files []string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), dirPermission); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	var python3 string
	var err error
	if pythonPath != "" {
		python3 = pythonPath
	} else {
		python3, err = findPython()
		if err != nil {
			return err
		}
	}

	if sitePackages != "" {
		sitePackages = resolveBazelExternal(sitePackages)
	}

	arguments := buildArgs(outputPath, files)
	cmd := exec.Command(python3, arguments...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = buildEnv(sitePackages)
	if err := cmd.Run(); err != nil {
		return sarif.WriteFailed(outputPath, "bandit", fmt.Sprintf("bandit failed to run: %v", err))
	}
	return finalize(outputPath)
}

func finalize(outputPath string) error {
	return sarif.Amend(outputPath, func(run map[string]any) {
		if _, exists := run["invocations"]; !exists {
			run["invocations"] = []any{map[string]any{"executionSuccessful": true}}
		}
		invocations, _ := run["invocations"].([]any)
		for _, invocationEntry := range invocations {
			invocation, _ := invocationEntry.(map[string]any)
			skipped := skippedFiles(invocation)
			if len(skipped) == 0 {
				continue
			}
			degraded := sarif.Degraded(fmt.Sprintf(
				"%d file(s) were skipped by bandit; results are incomplete. First: %s",
				len(skipped), skipped[0]))
			invocation["toolExecutionNotifications"] = append(existingNotifications(invocation), degraded.ToolExecutionNotifications[0])
		}
	})
}

func existingNotifications(invocation map[string]any) []any {
	notes, _ := invocation["toolExecutionNotifications"].([]any)
	return notes
}

func skippedFiles(invocation map[string]any) []string {
	var skipped []string
	notes, _ := invocation["toolConfigurationNotifications"].([]any)
	for _, noteEntry := range notes {
		notification, _ := noteEntry.(map[string]any)
		level, _ := notification["level"].(string)
		if level != "error" && level != "warning" {
			continue
		}
		message, _ := notification["message"].(map[string]any)
		text, _ := message["text"].(string)
		skipped = append(skipped, fmt.Sprintf("%s: %s", noteURI(notification), text))
	}
	return skipped
}

func noteURI(notification map[string]any) string {
	locations, _ := notification["locations"].([]any)
	if len(locations) == 0 {
		return "unknown file"
	}
	location, _ := locations[0].(map[string]any)
	physical, _ := location["physicalLocation"].(map[string]any)
	artifact, _ := physical["artifactLocation"].(map[string]any)
	uri, _ := artifact["uri"].(string)
	return uri
}

func buildArgs(outputPath string, files []string) []string {
	arguments := []string{
		"-m", "bandit",
		"--format", "sarif",
		"--exit-zero",
		"--output", outputPath,
	}
	return append(arguments, files...)
}

func buildEnv(sitePackages string) []string {
	environment := os.Environ()
	if sitePackages == "" {
		return environment
	}

	result := make([]string, 0, len(environment)+1)
	for _, item := range environment {
		if strings.HasPrefix(item, "PYTHONPATH=") {
			continue
		}
		result = append(result, item)
	}
	return append(result, "PYTHONPATH="+sitePackages)
}

func findPython() (string, error) {
	if p, err := exec.LookPath("python3"); err == nil {
		return p, nil
	}
	candidates := []string{
		"/usr/local/bin/python3",
		"/opt/homebrew/bin/python3",
		"/usr/bin/python3",
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", errors.New("python3 not found: ensure python3 is in PATH")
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
