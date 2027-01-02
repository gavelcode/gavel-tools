package wrapper

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const exitFindings = 1

type finding struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	EndLine   int    `json:"endLine"`
	Column    int    `json:"column"`
	EndColumn int    `json:"endColumn"`
	Level     string `json:"level"`
	Code      int    `json:"code"`
	Message   string `json:"message"`
}

func analyse(parsed options) ([]finding, sarif.Invocation, error) {
	files, err := loadFiles(parsed.files, parsed.context)
	if err != nil {
		return nil, sarif.Invocation{}, err
	}
	config, err := readConfig(parsed.config)
	if err != nil {
		return nil, sarif.Invocation{}, err
	}
	found, err := execute(parsed.shellcheck, files, config)
	if err != nil {
		return nil, sarif.Invocation{}, err
	}
	return interpret(found, files, parsed.sourcedByOthers)
}

func readConfig(configPath string) ([]byte, error) {
	if configPath == "" {
		return nil, nil
	}
	config, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", configPath, err)
	}
	return config, nil
}

func execute(shellcheck string, files []sourceFile, config []byte) ([]finding, error) {
	binary, _ := filepath.Abs(shellcheck)
	scratch, err := newSandbox()
	if err != nil {
		return nil, err
	}
	defer scratch.remove()
	if err := scratch.stage(files, config); err != nil {
		return nil, err
	}
	cmd := exec.Command(binary, arguments(files, config != nil)...)
	cmd.Dir = scratch.tree
	cmd.Env = scratch.environment()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil && !reportedFindings(err) {
		return nil, fmt.Errorf("shellcheck failed to run: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return decode(stdout.Bytes(), stderr.String())
}

func reportedFindings(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == exitFindings
}

func arguments(files []sourceFile, withConfig bool) []string {
	settings := "--norc"
	if withConfig {
		settings = "--rcfile=" + configName
	}
	list := []string{"--format=json1", "--source-path=SCRIPTDIR", "--source-path=.", settings, "--"}
	for _, file := range files {
		list = append(list, file.path)
	}
	return list
}

func decode(stdout []byte, stderr string) ([]finding, error) {
	var output struct {
		Comments []finding `json:"comments"`
	}
	if err := json.Unmarshal(stdout, &output); err != nil {
		return nil, fmt.Errorf("unreadable shellcheck output: %w: %s", err, strings.TrimSpace(stderr))
	}
	return output.Comments, nil
}

func interpret(found []finding, files []sourceFile, sourcedByOthers bool) ([]finding, sarif.Invocation, error) {
	if problems := configProblems(found); len(problems) > 0 {
		return nil, sarif.Invocation{}, fmt.Errorf("%s was not applied: %s", configName, strings.Join(problems, "; "))
	}
	reported := checkedOnly(found, files)
	if sourcedByOthers {
		reported = dropUnusedVariables(reported)
	} else {
		reported = dropUsedElsewhere(reported, files)
	}
	sortFindings(reported)
	return reported, invocationFor(reported), nil
}

func configProblems(found []finding) []string {
	var problems []string
	for _, item := range found {
		if item.File == configName {
			problem := fmt.Sprintf("%s:%d: %s", configName, item.Line, item.Message)
			if !slices.Contains(problems, problem) {
				problems = append(problems, problem)
			}
		}
	}
	return problems
}

func checkedOnly(found []finding, files []sourceFile) []finding {
	checked := map[string]bool{}
	for _, file := range files {
		checked[file.path] = file.checked
	}
	var owned []finding
	for _, item := range found {
		if checked[item.File] {
			owned = append(owned, item)
		}
	}
	return owned
}
