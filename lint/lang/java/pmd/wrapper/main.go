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
	missingArgCode    = 2
	dirPermission     = 0o755
	rulesetPermission = 0o644
)

const projectRulesetName = "pmd-ruleset.xml"

const pmdRuleset = `<?xml version="1.0"?>
<ruleset name="gavel" xmlns="http://pmd.sourceforge.net/ruleset/2.0.0">
  <rule ref="category/java/bestpractices.xml"/>
  <rule ref="category/java/codestyle.xml"/>
  <rule ref="category/java/design.xml">
    <exclude name="LoosePackageCoupling"/>
  </rule>
  <rule ref="category/java/documentation.xml"/>
  <rule ref="category/java/errorprone.xml"/>
  <rule ref="category/java/multithreading.xml"/>
  <rule ref="category/java/performance.xml"/>
  <rule ref="category/java/security.xml"/>
</ruleset>
`

func Main(arguments []string) int {
	flags := flag.NewFlagSet("pmd", flag.ExitOnError)
	pmdPath := flags.String("pmd", "", "Path to the pinned PMD executable")
	outputPath := flags.String("out", "", "SARIF output path")
	_ = flags.Parse(arguments)

	if *outputPath == "" {
		fmt.Fprintln(os.Stderr, "missing --out")
		return missingArgCode
	}
	files := flags.Args()
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "missing Java source files")
		return missingArgCode
	}

	if err := run(*pmdPath, *outputPath, files); err != nil {
		fmt.Fprintf(os.Stderr, "run pmd: %v\n", err)
		return 1
	}
	return 0
}

func run(pmdPath, outputPath string, files []string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), dirPermission); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	if pmdPath == "" {
		bin, err := exec.LookPath("pmd")
		if err != nil {
			return errors.New("pmd not found in PATH and --pmd was not provided")
		}
		pmdPath = bin
	}
	pmdPath = resolveBazelExternal(pmdPath)

	fileList, err := writeFileList(files)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(fileList) }()

	rulesetPath, rulesetIsTemporary, err := resolveRuleset(filepath.Dir(outputPath))
	if err != nil {
		return err
	}
	if rulesetIsTemporary {
		defer func() { _ = os.Remove(rulesetPath) }()
	}

	arguments := []string{
		"check",
		"--no-cache",
		"--no-fail-on-violation",
		"--format=sarif",
		"--report-file=" + outputPath,
		"--rulesets=" + rulesetPath,
		"--file-list=" + fileList,
	}
	cmd := exec.Command(pmdPath, arguments...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = commandEnv()
	if err := cmd.Run(); err != nil {
		if isRecoverable(err) {
			if degradeErr := degradeRecoverableErrors(outputPath); degradeErr == nil {
				return nil
			}
		}
		return sarif.WriteFailed(outputPath, "PMD", fmt.Sprintf("PMD failed to run: %v", err))
	}
	return sarif.MarkSuccessful(outputPath)
}

const recoverableErrorExitCode = 5

func isRecoverable(err error) bool {
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.ExitCode() == recoverableErrorExitCode
}

func degradeRecoverableErrors(outputPath string) error {
	return sarif.Amend(outputPath, func(run map[string]any) {
		run["invocations"] = []any{degradedInvocation(run)}
	})
}

func degradedInvocation(run map[string]any) sarif.Invocation {
	invocations, _ := run["invocations"].([]any)
	count := 0
	first := ""
	for _, entry := range invocations {
		invocation, _ := entry.(map[string]any)
		notes, _ := invocation["toolExecutionNotifications"].([]any)
		for _, noteEntry := range notes {
			note, _ := noteEntry.(map[string]any)
			message, _ := note["message"].(map[string]any)
			text, _ := message["text"].(string)
			if count == 0 {
				first = firstLine(text)
			}
			count++
		}
	}
	if count == 0 {
		return sarif.Degraded("PMD reported recoverable errors (exit 5); results are incomplete")
	}
	return sarif.Degraded(fmt.Sprintf(
		"%d file(s) could not be processed by PMD; results are incomplete. First: %s", count, first))
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return strings.TrimSpace(line)
}

func writeFileList(files []string) (_ string, err error) {
	listFile, createErr := os.CreateTemp("", "gavel-pmd-files-*")
	if createErr != nil {
		return "", fmt.Errorf("create file list: %w", createErr)
	}
	defer func() {
		if closeErr := listFile.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	for _, filePath := range files {
		if _, writeErr := fmt.Fprintln(listFile, filePath); writeErr != nil {
			return "", fmt.Errorf("write file list: %w", writeErr)
		}
	}
	return listFile.Name(), nil
}

func resolveRuleset(fallbackDir string) (string, bool, error) {
	if _, err := os.Stat(projectRulesetName); err == nil {
		return projectRulesetName, false, nil
	}
	path, err := writeRuleset(fallbackDir)
	return path, true, err
}

func writeRuleset(dir string) (string, error) {
	path := filepath.Join(dir, "gavel-pmd-ruleset.xml")
	if err := os.WriteFile(path, []byte(pmdRuleset), rulesetPermission); err != nil {
		return "", fmt.Errorf("write ruleset: %w", err)
	}
	return path, nil
}

func commandEnv() []string {
	environment := sanitizedEnv()
	if _, ok := lookupEnv(environment, "JAVA_HOME"); ok {
		return environment
	}

	javaHome := os.Getenv("JAVA_HOME")
	if javaHome != "" {
		return append(environment, "JAVA_HOME="+javaHome)
	}
	return environment
}

func sanitizedEnv() []string {
	environment := make([]string, 0, len(os.Environ()))
	for _, item := range os.Environ() {
		if strings.HasPrefix(item, "JAVA_HOME=") {
			continue
		}
		environment = append(environment, item)
	}
	return environment
}

func lookupEnv(environment []string, key string) (string, bool) {
	prefix := key + "="
	for _, item := range environment {
		if val, ok := strings.CutPrefix(item, prefix); ok {
			return val, true
		}
	}
	return "", false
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
