package wrapper

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fakeGolangciEmit = `#!/bin/sh
for a in "$@"; do case "$a" in --output.sarif.path=*) o="${a#--output.sarif.path=}";; esac; done
[ -n "$o" ] && printf '{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[]}]}' > "$o"
`

func writeFakeScript(t *testing.T, name string, exitCode int) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, name)
	script := fakeGolangciEmit + fmt.Sprintf("exit %d\n", exitCode)
	require.NoError(t, os.WriteFile(bin, []byte(script), 0o755))
	return bin
}

func TestExecute_MissingPackage(t *testing.T) {
	toolArgs := []string{"--out", "/tmp/out.sarif"}

	assert.Equal(t, 2, Main(toolArgs))
}

func TestExecute_MissingOut(t *testing.T) {
	toolArgs := []string{"--package", "./internal/order"}

	assert.Equal(t, 2, Main(toolArgs))
}

func TestExecute_RunError(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	toolArgs := []string{"--package", "./pkg", "--out", filepath.Join(dir, "out.sarif")}

	assert.Equal(t, 1, Main(toolArgs))
}

func TestExecute_Success(t *testing.T) {
	lint := writeFakeScript(t, "golangci-lint", 0)
	dir := t.TempDir()
	toolArgs := []string{"--golangci-lint", lint, "--package", "./pkg", "--out", filepath.Join(dir, "out.sarif")}

	assert.Equal(t, 0, Main(toolArgs))
}

func TestRun_MkdirAllError(t *testing.T) {
	lint := writeFakeScript(t, "golangci-lint", 0)

	err := runOnce(lintOptions{binary: lint, packageDir: "./pkg", outputPath: "/dev/null/impossible/out.sarif"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create output dir")
}

func TestRun_LintNotFound(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()

	err := runOnce(lintOptions{binary: "", packageDir: "./pkg", outputPath: filepath.Join(dir, "out.sarif")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestRun_LintFoundInPath(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "golangci-lint")
	require.NoError(t, os.WriteFile(bin, []byte(fakeGolangciEmit+"exit 0\n"), 0o755))
	t.Setenv("PATH", tmp)
	dir := t.TempDir()

	err := runOnce(lintOptions{binary: "", packageDir: "./pkg", outputPath: filepath.Join(dir, "out.sarif")})

	require.NoError(t, err)
}

func TestRun_CommandErrorWritesFailedSarif(t *testing.T) {
	lint := writeFakeScript(t, "golangci-lint", 1)
	dir := t.TempDir()
	out := filepath.Join(dir, "out.sarif")

	err := runOnce(lintOptions{binary: lint, packageDir: "./pkg", outputPath: out})

	require.NoError(t, err)
	data, readErr := os.ReadFile(out)
	require.NoError(t, readErr)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestRun_WithConfigFile(t *testing.T) {
	lint := writeFakeScript(t, "golangci-lint", 0)
	dir := t.TempDir()
	origDir, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(origDir) })
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte("linters:\n"), 0o644))

	err = runOnce(lintOptions{binary: lint, packageDir: "./pkg", outputPath: filepath.Join(dir, "out", "result.sarif")})

	require.NoError(t, err)
}

func TestBuildArgs_SkipTestsAddsFlag(t *testing.T) {
	args := buildLintArgs("./internal/order", "/tmp/out.sarif", true, "")

	assert.Contains(t, args, "--tests=false")
}

func TestBuildArgs_WithoutSkipTestsOmitsFlag(t *testing.T) {
	args := buildLintArgs("./internal/order", "/tmp/out.sarif", false, "")

	for _, arg := range args {
		assert.NotContains(t, arg, "--tests", "must not include --tests flag when skipTests is false")
	}
}

func TestBuildArgs_AlwaysHasRunAndPackage(t *testing.T) {
	args := buildLintArgs("./internal/order", "/tmp/out.sarif", false, "")

	assert.Equal(t, "run", args[0])
	assert.Equal(t, "./internal/order", args[1])
}

func TestBuildArgs_WithConfigFile(t *testing.T) {
	args := buildLintArgs("./pkg", "/tmp/out.sarif", false, "--config=.golangci.yml")

	assert.Contains(t, args, "--config=.golangci.yml")
}

func TestBuildArgs_SARIFOutput(t *testing.T) {
	args := buildLintArgs("./pkg", "/tmp/out.sarif", false, "")

	found := false
	for _, arg := range args {
		if strings.HasPrefix(arg, "--output.sarif.path=") {
			found = true
			assert.Equal(t, "--output.sarif.path=/tmp/out.sarif", arg)
		}
	}
	assert.True(t, found, "SARIF output path must be present")
}

func TestDriverEnv_PointsGolangciAtStaticDriver(t *testing.T) {
	env := envToMap(driverEnv(testCaches(t.TempDir()), toolPaths{driver: "/exec/driver", manifest: "/exec/manifest", goBinary: "", stdlibDir: ""}))

	assert.Equal(t, "/exec/driver", env["GOPACKAGESDRIVER"])
	assert.Equal(t, "/exec/manifest", env["GAVEL_PKG_JSON_MANIFEST"])
}

func TestDriverEnv_SetsStdlibPkgDir(t *testing.T) {
	env := envToMap(driverEnv(testCaches(t.TempDir()), toolPaths{driver: "", manifest: "", goBinary: "", stdlibDir: "/exec/stdlibpkg"}))

	assert.Equal(t, "/exec/stdlibpkg", env["GAVEL_STDLIB_PKG_DIR"])
}

func TestDriverEnv_OmitsStdlibPkgDirWhenEmpty(t *testing.T) {
	env := envToMap(driverEnv(testCaches(t.TempDir()), toolPaths{driver: "", manifest: "", goBinary: "", stdlibDir: ""}))

	_, ok := env["GAVEL_STDLIB_PKG_DIR"]
	assert.False(t, ok, "GAVEL_STDLIB_PKG_DIR must be absent when no --stdlib-pkg-dir is provided")
}

func TestDriverEnv_CutsNetwork(t *testing.T) {
	env := envToMap(driverEnv(testCaches(t.TempDir()), toolPaths{driver: "", manifest: "", goBinary: "", stdlibDir: ""}))

	assert.Equal(t, "off", env["GOPROXY"])
	assert.Equal(t, "off", env["GOSUMDB"])
	assert.Equal(t, "local", env["GOTOOLCHAIN"])
}

func TestDriverEnv_DerivesGOROOTFromSDK(t *testing.T) {
	env := envToMap(driverEnv(testCaches(t.TempDir()), toolPaths{driver: "", manifest: "", goBinary: "/sdk/go/bin/go", stdlibDir: ""}))

	assert.Equal(t, "/sdk/go", env["GOROOT"])
}

func TestDriverEnv_OmitsGOROOTWhenNoGoBinary(t *testing.T) {
	env := envToMap(driverEnv(testCaches(t.TempDir()), toolPaths{driver: "", manifest: "", goBinary: "", stdlibDir: ""}))

	_, ok := env["GOROOT"]
	assert.False(t, ok, "GOROOT must be absent when no --go is provided")
}

func TestDriverEnv_IsolatedCaches(t *testing.T) {
	cache := t.TempDir()
	env := envToMap(driverEnv(testCaches(cache), toolPaths{driver: "", manifest: "", goBinary: "", stdlibDir: ""}))

	assert.Equal(t, filepath.Join(cache, "build"), env["GOCACHE"])
	assert.Equal(t, filepath.Join(cache, "lint"), env["GOLANGCI_LINT_CACHE"])
}

func TestGoRoot_StripsBinGo(t *testing.T) {
	assert.Equal(t, "/sdk/root", goRoot("/sdk/root/bin/go"))
}

func TestBinPath_PrependsSDKBin(t *testing.T) {
	got := binPath("/sdk/root/bin/go")

	assert.True(t, strings.HasPrefix(got, "/sdk/root/bin:"), "SDK bin must come first so `go` resolves")
	assert.True(t, strings.HasSuffix(got, "/usr/bin:/bin"))
}

func TestBinPath_SystemOnlyWhenNoGo(t *testing.T) {
	assert.Equal(t, "/usr/bin:/bin", binPath(""))
}

func TestAbsOrSelf_MakesRelativeAbsolute(t *testing.T) {
	got := absOrSelf("rel/path")

	assert.True(t, filepath.IsAbs(got), "relative path should become absolute")
	assert.True(t, strings.HasSuffix(got, filepath.Join("rel", "path")))
}

func testCaches(dir string) cacheDirs {
	return cacheDirs{home: dir, goCache: filepath.Join(dir, "build"), lint: filepath.Join(dir, "lint")}
}

func envToMap(env []string) map[string]string {
	result := make(map[string]string, len(env))
	for _, item := range env {
		if key, val, ok := strings.Cut(item, "="); ok {
			result[key] = val
		}
	}
	return result
}

func TestLinkSelfAs_CreatesLauncherPointingAtThisBinary(t *testing.T) {
	dir := t.TempDir()

	launcher, err := linkSelfAs(dir, "gavel-packagesdriver")

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "gavel-packagesdriver"), launcher)
	self, err := os.Executable()
	require.NoError(t, err)
	target, err := os.Readlink(launcher)
	require.NoError(t, err)
	assert.Equal(t, self, target)
}

func TestLinkSelfAs_FailsWhenDirMissing(t *testing.T) {
	_, err := linkSelfAs(filepath.Join(t.TempDir(), "missing"), "x")

	assert.Error(t, err)
}

func TestRun_WithoutDriverFlagLaunchesSelfAsPackagesDriver(t *testing.T) {
	dir := t.TempDir()
	record := filepath.Join(dir, "driver.txt")
	script := fakeGolangciEmit + `[ -L "$GOPACKAGESDRIVER" ] && echo "link $GOPACKAGESDRIVER" > ` + record + "\nexit 0\n"
	lint := filepath.Join(dir, "golangci-lint")
	require.NoError(t, os.WriteFile(lint, []byte(script), 0o755))

	err := runOnce(lintOptions{binary: lint, packageDir: "./pkg", outputPath: filepath.Join(dir, "out.sarif")})

	require.NoError(t, err)
	got, readErr := os.ReadFile(record)
	require.NoError(t, readErr)
	assert.Contains(t, string(got), "link ")
	assert.Contains(t, string(got), "gavel-packagesdriver")
}

func TestOrSelfLauncher_KeepsExplicitDriver(t *testing.T) {
	got, err := orSelfLauncher("/explicit/driver", t.TempDir())

	require.NoError(t, err)
	assert.Equal(t, "/explicit/driver", got)
}

func TestOrSelfLauncher_LinksSelfWhenNoDriver(t *testing.T) {
	cacheDir := t.TempDir()

	got, err := orSelfLauncher("", cacheDir)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(cacheDir, DriverLauncherName), got)
}

func TestOrSelfLauncher_WrapsLinkFailure(t *testing.T) {
	_, err := orSelfLauncher("", filepath.Join(t.TempDir(), "missing"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create packages driver launcher")
}

func TestResolveBinary_KeepsExplicitPath(t *testing.T) {
	got, err := resolveBinary("/opt/golangci-lint")

	require.NoError(t, err)
	assert.Equal(t, "/opt/golangci-lint", got)
}

func TestExpandParamFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "p.params"), []byte("--package\npkg/a\n--skip-tests\n\n--out\nx\n"), 0o644))
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"expands single paramfile", []string{"@p.params"}, []string{"--package", "pkg/a", "--skip-tests", "", "--out", "x"}},
		{"leaves plain arguments", []string{"--package", "a"}, []string{"--package", "a"}},
		{"leaves an at-sign among several arguments", []string{"--package", "@a"}, []string{"--package", "@a"}},
		{"no arguments", nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := expandParamFile(tc.args, dir)

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestExpandParamFile_MissingFile(t *testing.T) {
	_, err := expandParamFile([]string{"@missing"}, t.TempDir())

	require.Error(t, err)
}

func TestMain_ExpandsParamFileInOneShotMode(t *testing.T) {
	lint := writeFakeScript(t, "golangci-lint", 0)
	dir := t.TempDir()
	out := filepath.Join(dir, "out.sarif")
	params := filepath.Join(dir, "a.params")
	require.NoError(t, os.WriteFile(params, []byte("--golangci-lint\n"+lint+"\n--package\npkg\n--out\n"+out+"\n"), 0o644))

	assert.Equal(t, 0, Main([]string{"@" + params}))
	assert.FileExists(t, out)
}

func TestMain_MissingParamFileIsAUsageError(t *testing.T) {
	assert.Equal(t, 2, Main([]string{"@" + filepath.Join(t.TempDir(), "missing")}))
}

func TestMain_RunErrorReturnsOne(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	lint := writeFakeScript(t, "golangci-lint", 0)

	code := Main([]string{"--golangci-lint", lint, "--package", "pkg", "--out", filepath.Join(t.TempDir(), "o.sarif")})

	assert.Equal(t, 1, code)
}

func TestExpandParamFile_EmptyFileYieldsNoArguments(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "empty"), nil, 0o644))

	got, err := expandParamFile([]string{"@" + filepath.Join(dir, "empty")}, "")

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestParseOptions_ReportsFlagErrorsWithoutExiting(t *testing.T) {
	_, err := parseOptions([]string{"--no-such-flag"}, flag.ContinueOnError, io.Discard)

	require.Error(t, err)
}

func TestAbsoluteIn(t *testing.T) {
	tests := []struct {
		name, baseDir, target, want string
	}{
		{"empty stays empty", "/base", "", ""},
		{"absolute stays", "/base", "/abs/x", "/abs/x"},
		{"relative joins base", "/base", "rel/x", "/base/rel/x"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, absoluteIn(tc.baseDir, tc.target))
		})
	}
}

func TestAbsoluteIn_RelativeWithoutBaseUsesWorkingDir(t *testing.T) {
	got := absoluteIn("", "rel/x")

	assert.True(t, filepath.IsAbs(got))
	assert.True(t, strings.HasSuffix(got, filepath.Join("rel", "x")))
}
