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

	// DriverLauncherName is the name the wrapper gives the symlink to its own
	// binary that it hands golangci-lint as GOPACKAGESDRIVER. The multi-call
	// binary recognises that argv[0] and runs the packages driver.
	DriverLauncherName = "gavel-packagesdriver"
)

// Main runs the golangci tool with args (the tool name already stripped) and
// returns the process exit code. With --persistent_worker it serves Bazel's
// JSON worker protocol instead of running once.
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

// expandParamFile replaces a lone @file argument by the file's lines, one
// argument per line (Bazel's "multiline" param file format). Relative paths
// resolve against baseDir, or the working directory when baseDir is empty.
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

// cacheDirs separates the lint cache from the other scratch locations so the
// worker can pick a lint cache per request.
type cacheDirs struct {
	home    string
	goCache string
	lint    string
}

// environment is everything that differs between a one-shot run and a worker
// request: where golangci-lint runs, how exec-root-relative paths resolve, and
// where its output goes.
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

// ambientConfigArg keeps the one-shot behaviour: use .golangci.yml when the
// working directory has one, else let golangci-lint search by itself.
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
	return sarif.MarkSuccessful(outputPath)
}

// absoluteIn anchors a relative path at baseDir, or at the working directory when
// baseDir is empty. Empty paths stay empty: they mean "not provided".
func absoluteIn(baseDir, target string) string {
	if target == "" || filepath.IsAbs(target) {
		return target
	}
	if baseDir == "" {
		return absOrSelf(target)
	}
	return filepath.Join(baseDir, target)
}

// resolveBinary keeps an explicit golangci-lint path, otherwise looks it up in PATH.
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

// orSelfLauncher keeps an explicit driver, otherwise makes this binary its own.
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

// linkSelfAs symlinks this executable as dir/name and returns the link. A
// GOPACKAGESDRIVER must be a plain executable path, so the multi-call binary
// serves as its own driver by being invoked under a different argv[0].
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

// driverEnv builds golangci-lint's environment for hermetic, sandboxed
// analysis: the static packages driver supplies the whole build graph from the
// manifest, so the network is off and the only Go toolchain is the pinned SDK
// behind GOROOT. golangci-lint inherits these and forwards them to the driver
// subprocess it spawns.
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

// toolPaths are the absolute locations golangci-lint and the driver are told
// about; they must not depend on the directory golangci-lint runs in.
type toolPaths struct {
	driver    string
	manifest  string
	goBinary  string
	stdlibDir string
}

// binPath puts the SDK's bin directory first so golangci-lint's auxiliary
// `go env` calls (gci formatter, gomod salt) resolve the pinned toolchain
// rather than failing on an empty PATH.
func binPath(goBinary string) string {
	system := "/usr/bin:/bin"
	if goBinary == "" {
		return system
	}
	return filepath.Dir(absOrSelf(goBinary)) + ":" + system
}

// goRoot derives GOROOT from the SDK go binary at <root>/bin/go.
func goRoot(goBinary string) string {
	return filepath.Dir(filepath.Dir(absOrSelf(goBinary)))
}

func absOrSelf(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}
