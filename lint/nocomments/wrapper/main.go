package wrapper

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	exitSuccess    = 0
	exitFailure    = 1
	exitUsage      = 2
	dirPermission  = 0o755
	filePermission = 0o644
)

func Main(arguments []string) int {
	flags := flag.NewFlagSet("nocomments", flag.ContinueOnError)
	outputPath := flags.String("out", "", "SARIF output path")
	if err := flags.Parse(arguments); err != nil {
		return exitUsage
	}
	if *outputPath == "" {
		fmt.Fprintln(os.Stderr, "missing --out")
		return exitUsage
	}
	if flags.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "missing source files")
		return exitUsage
	}
	if err := run(*outputPath, flags.Args()); err != nil {
		fmt.Fprintf(os.Stderr, "run nocomments: %v\n", err)
		return exitFailure
	}
	return exitSuccess
}

func run(outputPath string, files []string) error {
	var violations []nocomments.Violation
	var failures []string
	var unreadable []string
	for _, inputPath := range files {
		content, err := os.ReadFile(inputPath)
		if err != nil {
			failures = append(failures, fmt.Sprintf("could not read %s: %v", inputPath, err))
			continue
		}
		if !utf8.Valid(content) {
			if nocomments.Classify(inputPath).Kind == nocomments.KindChecked {
				unreadable = append(unreadable, inputPath)
			}
			continue
		}
		violations = append(violations, nocomments.Check(inputPath, string(content))...)
	}
	invocation := sarif.Successful()
	if len(unreadable) > 0 {
		invocation = sarif.Degraded(fmt.Sprintf(
			"%d file(s) are not valid UTF-8 and were not checked for comments; results are incomplete. First: %s",
			len(unreadable), unreadable[0]))
	}
	if len(failures) > 0 {
		invocation = sarif.Failed(failures...)
	}
	report := nocomments.RenderSARIF(violations, invocation)
	if err := os.MkdirAll(filepath.Dir(outputPath), dirPermission); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := os.WriteFile(outputPath, report, filePermission); err != nil {
		return fmt.Errorf("write SARIF: %w", err)
	}
	return nil
}
