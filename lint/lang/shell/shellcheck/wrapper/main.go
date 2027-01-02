package wrapper

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	exitFailure = 1
	exitUsage   = 2
)

type options struct {
	shellcheck      string
	out             string
	config          string
	context         []string
	sourcedByOthers bool
	files           []string
}

type paths []string

func (list *paths) String() string { return strings.Join(*list, ",") }

func (list *paths) Set(value string) error {
	*list = append(*list, value)
	return nil
}

func Main(arguments []string) int {
	parsed, ok := parseOptions(arguments)
	if !ok {
		return exitUsage
	}
	if err := run(parsed); err != nil {
		fmt.Fprintf(os.Stderr, "run shellcheck: %v\n", err)
		return exitFailure
	}
	return 0
}

func parseOptions(arguments []string) (options, bool) {
	var parsed options
	var context paths
	flags := flag.NewFlagSet(toolName, flag.ContinueOnError)
	flags.StringVar(&parsed.shellcheck, "shellcheck", "", "Path to the pinned ShellCheck executable")
	flags.StringVar(&parsed.out, "out", "", "SARIF output path")
	flags.StringVar(&parsed.config, "config", "", "Path to the project's .shellcheckrc")
	flags.Var(&context, "context", "Shell file ShellCheck may read to follow a source; its findings are not reported")
	flags.BoolVar(&parsed.sourcedByOthers, "sourced-by-others", false, "The checked files are libraries sourced by scripts the aspect cannot see")
	if err := flags.Parse(arguments); err != nil {
		return options{}, false
	}
	parsed.context = context
	parsed.files = flags.Args()
	if parsed.out == "" {
		fmt.Fprintln(os.Stderr, "missing --out")
		return options{}, false
	}
	if len(parsed.files) == 0 {
		fmt.Fprintln(os.Stderr, "missing shell files")
		return options{}, false
	}
	return parsed, true
}

func run(parsed options) error {
	if err := os.MkdirAll(filepath.Dir(parsed.out), dirPermission); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}
	findings, invocation, err := analyse(parsed)
	if err != nil {
		return sarif.WriteFailed(parsed.out, toolName, err.Error())
	}
	if err := os.WriteFile(parsed.out, render(findings, invocation), filePermission); err != nil {
		return fmt.Errorf("write SARIF: %w", err)
	}
	return nil
}
