package wrapper

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/sarif"
)

const (
	exitUsageError = 2
	dirPermission  = 0o755
	configFileName = ".golangci.yml"

	DriverLauncherName = "gavel-packagesdriver"
)

func Main(arguments []string) int {
	if slices.Contains(arguments, workerFlag) {
		return runWorker()
	}
	expanded, err := expandParamFile(arguments, "")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsageError
	}
	lintOpts, err := parseOptions(expanded, flag.ExitOnError, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsageError
	}
	if err := runOnce(lintOpts); err != nil {
		fmt.Fprintf(os.Stderr, "run golangci-lint: %v\n", err)
		return 1
	}
	return 0
}

type lintOptions struct {
	binary     string
	driver     string
	manifest   string
	goBinary   string
	stdlibDir  string
	packageDir string
	outputPath string
	skipTests  bool
	onlyFiles  []string
}

type fileList []string

func (files *fileList) String() string {
	return strings.Join(*files, ",")
}

func (files *fileList) Set(value string) error {
	*files = append(*files, value)
	return nil
}

func parseOptions(arguments []string, handling flag.ErrorHandling, usageOutput io.Writer) (lintOptions, error) {
	var lintOpts lintOptions
	flags := flag.NewFlagSet("golangci", handling)
	flags.SetOutput(usageOutput)
	flags.StringVar(&lintOpts.binary, "golangci-lint", "", "Path to the pinned golangci-lint binary")
	flags.StringVar(&lintOpts.driver, "driver", "", "Path to a gopackagesdriver executable (default: this binary under its launcher name)")
	flags.StringVar(&lintOpts.manifest, "manifest", "", "Path to the pkg.json manifest the driver reads")
	flags.StringVar(&lintOpts.goBinary, "go", "", "Path to the Go SDK binary, used to derive GOROOT")
	flags.StringVar(&lintOpts.stdlibDir, "stdlib-pkg-dir", "", "Directory of compiled stdlib .a archives, used as export data")
	flags.StringVar(&lintOpts.packageDir, "package", "", "Go package directory to lint")
	flags.StringVar(&lintOpts.outputPath, "out", "", "SARIF output path")
	flags.BoolVar(&lintOpts.skipTests, "skip-tests", false, "Exclude test files from analysis")
	flags.Var((*fileList)(&lintOpts.onlyFiles), "only-file", "Report only the findings of this file; repeat for each file (default: every file of the package)")
	if err := flags.Parse(arguments); err != nil {
		return lintOptions{}, fmt.Errorf("parse arguments: %w", err)
	}
	if lintOpts.packageDir == "" {
		return lintOptions{}, errors.New("missing --package")
	}
	if lintOpts.outputPath == "" {
		return lintOptions{}, errors.New("missing --out")
	}
	return lintOpts, nil
}

func expandParamFile(arguments []string, baseDir string) ([]string, error) {
	if len(arguments) != 1 || !strings.HasPrefix(arguments[0], "@") {
		return arguments, nil
	}
	path := strings.TrimPrefix(arguments[0], "@")
	if baseDir != "" && !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read param file: %w", err)
	}
	trimmed := strings.TrimSuffix(string(content), "\n")
	if trimmed == "" {
		return nil, nil
	}
	return strings.Split(trimmed, "\n"), nil
}

type cacheDirs struct {
	home    string
	goCache string
	lint    string
}

type environment struct {
	ctx       context.Context
	caches    cacheDirs
	execRoot  string
	workDir   string
	configArg string
	stdout    io.Writer
	stderr    io.Writer
}

func runOnce(lintOpts lintOptions) (err error) {
	scratch, err := os.MkdirTemp("", "gavel-golangci-cache-*")
	if err != nil {
		return fmt.Errorf("create cache dir: %w", err)
	}
	defer func() {
		if removeErr := os.RemoveAll(scratch); removeErr != nil && err == nil {
			err = removeErr
		}
	}()
	return lint(lintOpts, environment{
		ctx:       context.Background(),
		caches:    cacheDirs{home: scratch, goCache: filepath.Join(scratch, "build"), lint: filepath.Join(scratch, "lint")},
		configArg: ambientConfigArg(),
		stdout:    os.Stdout,
		stderr:    os.Stderr,
	})
}

func ambientConfigArg() string {
	if _, err := os.Stat(configFileName); err == nil {
		return "--config=" + configFileName
	}
	return ""
}

func lint(lintOpts lintOptions, runEnv environment) error {
	outputPath := absoluteIn(runEnv.execRoot, lintOpts.outputPath)
	if err := os.MkdirAll(filepath.Dir(outputPath), dirPermission); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	binary := lintOpts.binary
	if runEnv.execRoot != "" && binary != "" {
		binary = absoluteIn(runEnv.execRoot, binary)
	}
	binary, err := resolveBinary(binary)
	if err != nil {
		return err
	}

	driver, err := orSelfLauncher(lintOpts.driver, runEnv.caches.home)
	if err != nil {
		return err
	}
	tools := toolPaths{
		driver:    absoluteIn(runEnv.workDir, driver),
		manifest:  absoluteIn(runEnv.workDir, lintOpts.manifest),
		goBinary:  absoluteIn(runEnv.workDir, lintOpts.goBinary),
		stdlibDir: absoluteIn(runEnv.workDir, lintOpts.stdlibDir),
	}
	arguments := buildLintArgs("./"+filepath.ToSlash(lintOpts.packageDir), outputPath, lintOpts.skipTests, runEnv.configArg)
	cmd := exec.CommandContext(runEnv.ctx, binary, arguments...)
	cmd.Dir = runEnv.workDir
	cmd.Stdout = runEnv.stdout
	cmd.Stderr = runEnv.stderr
	cmd.Env = driverEnv(runEnv.caches, tools)
	if runErr := cmd.Run(); runErr != nil {
		if ctxErr := runEnv.ctx.Err(); ctxErr != nil {
			return fmt.Errorf("golangci-lint interrupted: %w", ctxErr)
		}
		return sarif.WriteFailed(outputPath, "golangci-lint", fmt.Sprintf("golangci-lint failed to run: %v", runErr))
	}
	return finalize(outputPath, lintOpts.onlyFiles)
}

const typecheckRuleID = "typecheck"

func finalize(outputPath string, onlyFiles []string) error {
	return sarif.Amend(outputPath, func(runEntry map[string]any) {
		keepFiles(runEntry, onlyFiles)
		if _, exists := runEntry["invocations"]; !exists {
			runEntry["invocations"] = []any{map[string]any{"executionSuccessful": true}}
		}
		count, first := typecheckErrors(runEntry)
		if count == 0 {
			return
		}
		invocations, _ := runEntry["invocations"].([]any)
		for _, invocationEntry := range invocations {
			invocation, _ := invocationEntry.(map[string]any)
			degraded := sarif.Degraded(fmt.Sprintf(
				"%d type-check error(s) kept golangci-lint from analysing the package; results are incomplete. First: %s",
				count, first))
			notes, _ := invocation["toolExecutionNotifications"].([]any)
			invocation["toolExecutionNotifications"] = append(notes, degraded.ToolExecutionNotifications[0])
		}
	})
}

func keepFiles(runEntry map[string]any, onlyFiles []string) {
	if len(onlyFiles) == 0 {
		return
	}
	wanted := map[string]bool{}
	for _, file := range onlyFiles {
		wanted[filepath.ToSlash(filepath.Clean(file))] = true
	}
	results, _ := runEntry["results"].([]any)
	retained := make([]any, 0, len(results))
	for _, entry := range results {
		result, _ := entry.(map[string]any)
		if isOfFiles(result, wanted) {
			retained = append(retained, entry)
		}
	}
	runEntry["results"] = retained
}

func isOfFiles(result map[string]any, wanted map[string]bool) bool {
	if ruleID, _ := result["ruleId"].(string); ruleID == typecheckRuleID {
		return true
	}
	locations, _ := result["locations"].([]any)
	if len(locations) == 0 {
		return true
	}
	location, _ := locations[0].(map[string]any)
	physical, _ := location["physicalLocation"].(map[string]any)
	artifact, _ := physical["artifactLocation"].(map[string]any)
	uri, _ := artifact["uri"].(string)
	return wanted[filepath.ToSlash(filepath.Clean(uri))]
}

func typecheckErrors(runEntry map[string]any) (int, string) {
	count := 0
	first := ""
	results, _ := runEntry["results"].([]any)
	for _, entry := range results {
		result, _ := entry.(map[string]any)
		if ruleID, _ := result["ruleId"].(string); ruleID != typecheckRuleID {
			continue
		}
		if count == 0 {
			first = describeResult(result)
		}
		count++
	}
	return count, first
}

func describeResult(result map[string]any) string {
	message, _ := result["message"].(map[string]any)
	messageText, _ := message["text"].(string)
	messageText = strings.TrimSpace(messageText)
	if index := strings.LastIndex(messageText, "\n"); index >= 0 {
		messageText = strings.TrimSpace(messageText[index+1:])
	}
	locations, _ := result["locations"].([]any)
	if len(locations) == 0 {
		return messageText
	}
	location, _ := locations[0].(map[string]any)
	physical, _ := location["physicalLocation"].(map[string]any)
	artifact, _ := physical["artifactLocation"].(map[string]any)
	region, _ := physical["region"].(map[string]any)
	uri, _ := artifact["uri"].(string)
	line, _ := region["startLine"].(float64)
	return fmt.Sprintf("%s:%d: %s", uri, int(line), messageText)
}

func absoluteIn(baseDir, target string) string {
	if target == "" || filepath.IsAbs(target) {
		return target
	}
	if baseDir == "" {
		return absOrSelf(target)
	}
	return filepath.Join(baseDir, target)
}

func resolveBinary(binary string) (string, error) {
	if binary != "" {
		return binary, nil
	}
	found, err := exec.LookPath("golangci-lint")
	if err != nil {
		return "", errors.New("golangci-lint not found in PATH and --golangci-lint was not provided")
	}
	return found, nil
}

func orSelfLauncher(driver, cacheDir string) (string, error) {
	if driver != "" {
		return driver, nil
	}
	launcher, err := linkSelfAs(cacheDir, DriverLauncherName)
	if err != nil {
		return "", fmt.Errorf("create packages driver launcher: %w", err)
	}
	return launcher, nil
}

func linkSelfAs(directory, launcherName string) (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	if abs, absErr := filepath.Abs(executable); absErr == nil {
		executable = abs
	}
	launcher := filepath.Join(directory, launcherName)
	if err := os.Symlink(executable, launcher); err != nil {
		return "", err
	}
	return launcher, nil
}

func buildLintArgs(packageDir, outputPath string, skipTests bool, configArg string) []string {
	arguments := []string{
		"run",
		packageDir,
		"--issues-exit-code=0",
		"--allow-parallel-runners",
		"--max-issues-per-linter=0",
		"--max-same-issues=0",
		"--output.sarif.path=" + outputPath,
	}
	if skipTests {
		arguments = append(arguments, "--tests=false")
	}
	if configArg != "" {
		arguments = append(arguments, configArg)
	}
	return arguments
}

func driverEnv(caches cacheDirs, tools toolPaths) []string {
	environment := []string{
		"PATH=" + binPath(tools.goBinary),
		"HOME=" + caches.home,
		"GOPROXY=off",
		"GOSUMDB=off",
		"GOTOOLCHAIN=local",
		"GOFLAGS=-mod=mod",
		"GOCACHE=" + caches.goCache,
		"GOLANGCI_LINT_CACHE=" + caches.lint,
	}
	if tools.driver != "" {
		environment = append(environment, "GOPACKAGESDRIVER="+tools.driver)
	}
	if tools.manifest != "" {
		environment = append(environment, "GAVEL_PKG_JSON_MANIFEST="+tools.manifest)
	}
	if tools.goBinary != "" {
		environment = append(environment, "GOROOT="+goRoot(tools.goBinary))
	}
	if tools.stdlibDir != "" {
		environment = append(environment, "GAVEL_STDLIB_PKG_DIR="+tools.stdlibDir)
	}
	return environment
}

type toolPaths struct {
	driver    string
	manifest  string
	goBinary  string
	stdlibDir string
}

func binPath(goBinary string) string {
	system := "/usr/bin:/bin"
	if goBinary == "" {
		return system
	}
	return filepath.Dir(absOrSelf(goBinary)) + ":" + system
}

func goRoot(goBinary string) string {
	return filepath.Dir(filepath.Dir(absOrSelf(goBinary)))
}

func absOrSelf(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}
