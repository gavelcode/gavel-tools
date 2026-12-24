package wrapper

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/archtest"
	"github.com/gavelcode/gavel-tools/lint/sarif"
)

var javaSourceRoots = []string{"src/main/java/", "src/test/java/"}

const (
	pathSeparator  = "/"
	missingArgCode = 2
	dirPermission  = 0o755
)

func Main(arguments []string) int {
	flags := flag.NewFlagSet("java-archtest", flag.ExitOnError)
	config := flags.String("config", "", "Path to architecture.yml")
	outputPath := flags.String("out", "", "SARIF output path")
	_ = flags.Parse(arguments)

	if *config == "" {
		fmt.Fprintln(os.Stderr, "missing --config")
		return missingArgCode
	}
	if *outputPath == "" {
		fmt.Fprintln(os.Stderr, "missing --out")
		return missingArgCode
	}

	files := flags.Args()
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "missing Java source files")
		return missingArgCode
	}

	if err := run(*config, *outputPath, files); err != nil {
		fmt.Fprintf(os.Stderr, "run archtest: %v\n", err)
		return 1
	}
	return 0
}

func run(configPath, outputPath string, files []string) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), dirPermission); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	config, err := archtest.LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if err := validateLayers(config.Layers); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	var allViolations []archtest.Violation
	var failures []string
	for _, sourceFile := range files {
		violations, err := evaluateFile(sourceFile, config)
		if err != nil {
			failures = append(failures, fmt.Sprintf("could not analyze %s: %v", sourceFile, err))
			continue
		}
		allViolations = append(allViolations, violations...)
	}

	invocation := sarif.Successful()
	if len(failures) > 0 {
		invocation = sarif.Failed(failures...)
	}
	if err := archtest.WriteSARIFWithInvocation(outputPath, "gavel-archtest-java", allViolations, invocation); err != nil {
		return fmt.Errorf("write sarif: %w", err)
	}
	return nil
}

func evaluateFile(sourceFile string, config archtest.Config) ([]archtest.Violation, error) {
	layers := packageSpaceLayers(config.Layers)
	layer, err := archtest.ResolveLayer(packagePath(filepath.Dir(sourceFile)), layers, config.Rules)
	if err != nil {
		return nil, err
	}
	if layer == "" {
		return nil, nil
	}

	imports, err := parseJavaImports(sourceFile)
	if err != nil {
		return nil, err
	}

	return archtest.Evaluate(sourceFile, layer, imports, layers, config.Rules)
}

func validateLayers(layers map[string][]string) error {
	names := make([]string, 0, len(layers))
	for name := range layers {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, name := range names {
		for _, pattern := range layers[name] {
			if selectsModuleOnly(pattern) {
				return fmt.Errorf("layer %q: pattern %q selects a module, not a package; Java archtest resolves layers by package, use a package pattern such as \"com/acme/app/...\" or \"**/com/acme/app/...\"", name, pattern)
			}
		}
	}
	return nil
}

func selectsModuleOnly(pattern string) bool {
	stripped := packagePath(pattern)
	if stripped == strings.TrimSuffix(filepath.ToSlash(pattern), pathSeparator) {
		return false
	}
	for _, segment := range strings.Split(stripped, pathSeparator) {
		if segment != "" && segment != "..." && segment != "**" {
			return false
		}
	}
	return true
}

func packageSpaceLayers(layers map[string][]string) map[string][]string {
	result := make(map[string][]string, len(layers))
	for name, patterns := range layers {
		normalized := make([]string, 0, len(patterns))
		for _, pattern := range patterns {
			normalized = append(normalized, packagePath(pattern))
		}
		result[name] = normalized
	}
	return result
}

func packagePath(path string) string {
	normalized := filepath.ToSlash(path) + pathSeparator
	rootEnd := -1
	for _, root := range javaSourceRoots {
		if end := sourceRootEnd(normalized, root); end >= 0 && (rootEnd < 0 || end < rootEnd) {
			rootEnd = end
		}
	}
	if rootEnd < 0 {
		return strings.TrimSuffix(normalized, pathSeparator)
	}
	return strings.TrimSuffix(normalized[rootEnd:], pathSeparator)
}

func sourceRootEnd(path, root string) int {
	if strings.HasPrefix(path, root) {
		return len(root)
	}
	if idx := strings.Index(path, pathSeparator+root); idx >= 0 {
		return idx + 1 + len(root)
	}
	return -1
}

func javaImportToPackagePath(importStmt string) string {
	importStmt = strings.TrimSuffix(importStmt, ";")
	importStmt = strings.TrimSpace(importStmt)

	if pkg, ok := strings.CutSuffix(importStmt, ".*"); ok {
		return strings.ReplaceAll(pkg, ".", "/")
	}

	lastDot := strings.LastIndex(importStmt, ".")
	if lastDot < 0 {
		return importStmt
	}

	packagePart := importStmt[:lastDot]
	return strings.ReplaceAll(packagePart, ".", "/")
}

func parseJavaImports(filePath string) (_ []archtest.Import, err error) {
	sourceFile, openErr := os.Open(filePath)
	if openErr != nil {
		return nil, fmt.Errorf("open %s: %w", filePath, openErr)
	}
	defer func() {
		if closeErr := sourceFile.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	var imports []archtest.Import
	scanner := bufio.NewScanner(sourceFile)
	lineNum := 0
	inBlockComment := false
	pastPreamble := false

	for scanner.Scan() {
		lineNum++
		trimmed, skip := cleanJavaCommentLine(strings.TrimSpace(scanner.Text()), &inBlockComment)
		if skip {
			continue
		}
		if collectJavaImport(trimmed, lineNum, &pastPreamble, &imports) {
			break
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan %s: %w", filePath, err)
	}

	return imports, nil
}

func collectJavaImport(trimmed string, lineNum int, pastPreamble *bool, imports *[]archtest.Import) bool {
	if strings.HasPrefix(trimmed, "package ") {
		return false
	}
	if strings.HasPrefix(trimmed, "import ") {
		*pastPreamble = true
		addJavaImport(trimmed, lineNum, imports)
		return false
	}
	return *pastPreamble || isJavaDeclaration(trimmed)
}

func cleanJavaCommentLine(trimmed string, inBlockComment *bool) (string, bool) {
	if *inBlockComment {
		idx := strings.Index(trimmed, "*/")
		if idx < 0 {
			return "", true
		}
		*inBlockComment = false
		trimmed = strings.TrimSpace(trimmed[idx+2:])
		if trimmed == "" {
			return "", true
		}
	}
	trimmed = stripInlineBlockComments(trimmed)
	if strings.HasPrefix(trimmed, "//") || trimmed == "" {
		return "", true
	}
	if commentStart := strings.Index(trimmed, "/*"); commentStart >= 0 && !strings.Contains(trimmed[commentStart:], "*/") {
		*inBlockComment = true
		trimmed = strings.TrimSpace(trimmed[:commentStart])
		if trimmed == "" {
			return "", true
		}
	}
	return trimmed, false
}

func addJavaImport(trimmed string, lineNum int, imports *[]archtest.Import) {
	raw := strings.TrimPrefix(trimmed, "import ")
	raw = strings.TrimPrefix(raw, "static ")
	raw = strings.TrimSuffix(raw, ";")
	raw = strings.TrimSpace(raw)
	if pkgPath := javaImportToPackagePath(raw); pkgPath != "" {
		*imports = append(*imports, archtest.Import{Path: pkgPath, Line: lineNum})
	}
}

func isJavaDeclaration(lineText string) bool {
	declarationPrefixes := []string{
		"public ", "private ", "protected ",
		"class ", "interface ", "enum ", "record ",
		"abstract ", "final ", "@",
	}
	for _, prefix := range declarationPrefixes {
		if strings.HasPrefix(lineText, prefix) {
			return true
		}
	}
	return false
}

func stripInlineBlockComments(lineText string) string {
	for {
		start := strings.Index(lineText, "/*")
		if start < 0 {
			return lineText
		}
		end := strings.Index(lineText[start+2:], "*/")
		if end < 0 {
			return lineText
		}
		lineText = lineText[:start] + lineText[start+2+end+2:]
	}
}
