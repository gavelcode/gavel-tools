package wrapper

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gavelcode/gavel-tools/lint/archtest"
	"github.com/gavelcode/gavel-tools/lint/lang/rust/resolve"
	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	exitCodeUsageError = 2
	dirPermission      = 0o755
)

func Main(arguments []string) int {
	flags := flag.NewFlagSet("rust-archtest", flag.ExitOnError)
	config := flags.String("config", "", "Path to architecture.yml")
	outputPath := flags.String("out", "", "SARIF output path")
	packageName := flags.String("package", "", "Bazel package of the crate being checked")
	rootFile := flags.String("root", "", "Root source file of the crate being checked")
	crates := crateFlag{}
	flags.Var(crates, "crate", "Direct dependency as crate_name=directory of its root file (repeatable)")
	_ = flags.Parse(arguments)

	if *config == "" {
		fmt.Fprintln(os.Stderr, "missing --config")
		return exitCodeUsageError
	}
	if *outputPath == "" {
		fmt.Fprintln(os.Stderr, "missing --out")
		return exitCodeUsageError
	}

	files := flags.Args()
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "missing Rust source files")
		return exitCodeUsageError
	}

	crateConfig := resolve.Config{Root: *rootFile, Package: *packageName, Crates: crates}
	if err := run(*config, *outputPath, files, crateConfig); err != nil {
		fmt.Fprintf(os.Stderr, "run rust archtest: %v\n", err)
		return 1
	}
	return 0
}

func run(configPath, outputPath string, files []string, crateConfig resolve.Config) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), dirPermission); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	config, err := archtest.LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	sources, failures := readSources(files)
	crate := resolve.Build(crateConfig, sources)
	report := archtest.NewReport(config)
	for _, source := range sources {
		analysis, err := evaluateFile(source.Path, crate, config)
		if err != nil {
			failures = append(failures, fmt.Sprintf("could not analyze %s: %v", source.Path, err))
			continue
		}
		report.Add(analysis)
	}

	invocation := sarif.Successful()
	if len(failures) > 0 {
		invocation = sarif.Failed(failures...)
	}
	if err := archtest.WriteReport(outputPath, "rust_archtest", report, invocation); err != nil {
		return fmt.Errorf("write sarif: %w", err)
	}
	return nil
}

func readSources(paths []string) ([]resolve.File, []string) {
	var sources []resolve.File
	var failures []string
	for _, sourcePath := range paths {
		content, err := os.ReadFile(sourcePath)
		if err != nil {
			failures = append(failures, fmt.Sprintf("could not analyze %s: read %s: %v", sourcePath, sourcePath, err))
			continue
		}
		sources = append(sources, resolve.Parse(sourcePath, string(content)))
	}
	return sources, failures
}
