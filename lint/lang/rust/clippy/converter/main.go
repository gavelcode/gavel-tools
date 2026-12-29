package converter

import (
	"flag"
	"fmt"
	"os"
)

const (
	exitCodeUsageError = 2
	filePermission     = 0o644
)

func Main(args []string) int {
	fs := flag.NewFlagSet("clippy-convert", flag.ContinueOnError)
	inputPath := fs.String("in", "", "Input file (rustc JSON diagnostics)")
	outputPath := fs.String("out", "", "Output file (SARIF)")
	rootFile := fs.String("root", "", "Root source file of the crate, where lints about the whole crate are reported")
	if err := fs.Parse(args); err != nil {
		return exitCodeUsageError
	}

	if *inputPath == "" || *outputPath == "" {
		fmt.Fprintln(os.Stderr, "usage: gavel-lint clippy-convert --in <diagnostics.json> --out <output.sarif>")
		return exitCodeUsageError
	}

	inputData, err := os.ReadFile(*inputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read input: %v\n", err)
		return 1
	}

	sarif, err := Convert(inputData, *rootFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "convert: %v\n", err)
		return 1
	}

	if err := os.WriteFile(*outputPath, sarif, filePermission); err != nil {
		fmt.Fprintf(os.Stderr, "write output: %v\n", err)
		return 1
	}
	return 0
}
