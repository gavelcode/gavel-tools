package validatebridge

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	exitViolations = 1
	exitUsageError = 2
)

func Main(arguments []string) int {
	return run(arguments, os.Stdout, os.Stderr)
}

func run(files []string, stdout, stderr io.Writer) int {
	if len(files) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: gavel-lint validate-bridge FILE.sarif...")
		return exitUsageError
	}
	exitCode := 0
	for _, sarifPath := range files {
		data, err := os.ReadFile(resolve(sarifPath))
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "validate-bridge: %v\n", err)
			return exitUsageError
		}
		for _, problem := range sarif.ValidateBridge(data) {
			_, _ = fmt.Fprintf(stdout, "%s: %s\n", sarifPath, problem)
			exitCode = exitViolations
		}
	}
	return exitCode
}

func resolve(file string) string {
	if workingDir := os.Getenv("BUILD_WORKING_DIRECTORY"); workingDir != "" && !filepath.IsAbs(file) {
		return filepath.Join(workingDir, file)
	}
	return file
}
