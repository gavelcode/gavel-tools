package wrapper

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
	"github.com/gavelcode/gavel-tools/lint/lang/go/dddcheck/extractor"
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
	flags := flag.NewFlagSet("go-dddcheck", flag.ContinueOnError)
	configPath := flags.String("config", "", "Path to architecture.yml")
	outputPath := flags.String("out", "", "SARIF output path")
	if err := flags.Parse(arguments); err != nil {
		return exitUsage
	}
	if *configPath == "" {
		fmt.Fprintln(os.Stderr, "missing --config")
		return exitUsage
	}
	if *outputPath == "" {
		fmt.Fprintln(os.Stderr, "missing --out")
		return exitUsage
	}
	if flags.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "missing Go source files")
		return exitUsage
	}
	if err := run(*configPath, *outputPath, flags.Args()); err != nil {
		fmt.Fprintf(os.Stderr, "run dddcheck: %v\n", err)
		return exitFailure
	}
	return exitSuccess
}

func run(configPath, outputPath string, files []string) error {
	config, err := dddcheck.LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	sources, failures := readSources(files)
	extracted, extractionFailures := extractor.Extract(sources)
	for _, failure := range extractionFailures {
		failures = append(failures, failure.Error())
	}
	invocation := sarif.Successful()
	if len(failures) > 0 {
		invocation = sarif.Failed(failures...)
	}
	report := dddcheck.RenderSARIF(dddcheck.Check(config, extracted), invocation)
	if err := os.MkdirAll(filepath.Dir(outputPath), dirPermission); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := os.WriteFile(outputPath, report, filePermission); err != nil {
		return fmt.Errorf("write SARIF: %w", err)
	}
	return nil
}

func readSources(files []string) ([]extractor.Source, []string) {
	var sources []extractor.Source
	var failures []string
	for _, inputPath := range files {
		content, err := os.ReadFile(inputPath)
		if err != nil {
			failures = append(failures, fmt.Sprintf("could not read %s: %v", inputPath, err))
			continue
		}
		sources = append(sources, extractor.Source{Path: inputPath, Content: content})
	}
	return sources, failures
}
