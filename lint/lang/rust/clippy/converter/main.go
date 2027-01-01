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

func Main(arguments []string) int {
	fs := flag.NewFlagSet("clippy-convert", flag.ContinueOnError)
	inputPath := fs.String("in", "", "Input file (rustc JSON diagnostics)")
	outputPath := fs.String("out", "", "Output file (SARIF)")
	rootFile := fs.String("root", "", "Root source file of the crate, where lints about the whole crate are reported")
	driver := fs.String("clippy-driver", "", "Path of the toolchain's clippy-driver, asked for the default level of every lint")
	if err := fs.Parse(arguments); err != nil {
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

	sarif, err := Convert(inputData, *rootFile, levelOptions(*driver)...)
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

func levelOptions(driver string) []Option {
	if driver == "" {
		return nil
	}
	levels, err := LoadLevels(driver)
	if err != nil {
		return []Option{WithNotes(fmt.Sprintf(
			"could not read the default levels of the lints from %s (%v); lints Clippy denies by default are reported as warnings",
			driver, err))}
	}
	return []Option{WithDefaultLevels(levels)}
}
