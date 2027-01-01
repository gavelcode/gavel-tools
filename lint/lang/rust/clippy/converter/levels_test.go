package converter_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/clippy/converter"
)

func noteChild(message, source string, highlightStart, highlightEnd int) string {
	encoded, _ := json.Marshal(source)
	return `{"message":"` + message + `","level":"note","spans":[{"file_name":"a.rs","line_start":1,"line_end":1,"column_start":1,"column_end":2,"is_primary":true,"text":[{"text":` + string(encoded) + `,"highlight_start":` + itoa(highlightStart) + `,"highlight_end":` + itoa(highlightEnd) + `}]}],"children":[]}`
}

func plainChild(message string) string {
	return `{"message":` + quote(message) + `,"level":"note","spans":[],"children":[]}`
}

func quote(text string) string {
	encoded, _ := json.Marshal(text)
	return string(encoded)
}

func itoa(value int) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func lint(code, level string, children ...string) string {
	return `{"$message_type":"diagnostic","message":"m","code":{"code":"` + code + `","explanation":null},"level":"` + level + `","spans":[{"file_name":"a.rs","line_start":1,"line_end":1,"column_start":1,"column_end":2,"is_primary":true,"text":[]}],"children":[` + strings.Join(children, ",") + `],"rendered":""}` + "\n"
}

func levelsOf(t *testing.T, input string, options ...converter.Option) []string {
	t.Helper()
	sarif, err := converter.Convert([]byte(input), "", options...)
	require.NoError(t, err)
	var levels []string
	for _, result := range runOf(t, sarif)["results"].([]any) {
		levels = append(levels, result.(map[string]any)["level"].(string))
	}
	return levels
}

var defaults = converter.Levels{"clippy::eq_op": "error", "clippy::needless_return": "warning", "arithmetic_overflow": "error"}

func TestLevelsAreLeftAloneWithoutDefaultsOrNotes(t *testing.T) {
	assert.Equal(t, []string{"warning", "error"}, levelsOf(t, lint("clippy::eq_op", "warning")+lint("clippy::ptr_arg", "error")))
}

func TestALintThatClippyDeniesByDefaultIsAnErrorAgain(t *testing.T) {
	input := lint("clippy::eq_op", "warning", plainChild("`#[warn(clippy::eq_op)]` on by default")) + lint("clippy::needless_return", "warning")

	assert.Equal(t, []string{"error", "warning"}, levelsOf(t, input, converter.WithDefaultLevels(defaults)))
}

func TestALintWithoutADefaultKeepsTheLevelItWasReportedAt(t *testing.T) {
	assert.Equal(t, []string{"warning"}, levelsOf(t, lint("clippy::unknown_lint", "warning"), converter.WithDefaultLevels(defaults)))
}

func TestTheLevelAttributeOfTheCodeWins(t *testing.T) {
	tests := []struct {
		name   string
		source string
		start  int
		end    int
		want   string
	}{
		{"deny", "#![deny(clippy::needless_return)]", 9, 32, "error"},
		{"forbid", "#![forbid(clippy::needless_return)]", 11, 34, "error"},
		{"warn on a lint denied by default", "#![warn(clippy::eq_op)]", 9, 21, "warning"},
		{"second attribute of a line", "#![warn(clippy::a)] #![deny(clippy::eq_op)]", 30, 42, "error"},
		{"first attribute of a line", "#![deny(clippy::eq_op)] #![warn(clippy::a)]", 9, 21, "error"},
		{"lints listed in one attribute", "#[deny(clippy::a, clippy::eq_op)]", 19, 31, "error"},
		{"conditional attribute", "#![cfg_attr(test, warn(clippy::eq_op))]", 25, 37, "warning"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := lint("clippy::eq_op", "warning", noteChild("the lint level is defined here", test.source, test.start, test.end))

			assert.Equal(t, []string{test.want}, levelsOf(t, input, converter.WithDefaultLevels(defaults)))
		})
	}
}

func TestFlagsOfTheCommandLine(t *testing.T) {
	tests := []struct {
		name string
		note string
		want string
	}{
		{"deny", "requested on the command line with `-D clippy::needless-return`", "error"},
		{"forbid", "requested on the command line with `-F clippy::needless-return`", "error"},
		{"warn", "requested on the command line with `-W clippy::needless-return`", "warning"},
		{"deny implied by a group", "`-D clippy::needless-return` implied by `-D clippy::all`", "error"},
		{"forbid implied by a group", "`-F clippy::needless-return` implied by `-F clippy::all`", "error"},
		{"deny implied by warnings follows the default", "`-D clippy::needless-return` implied by `-D warnings`", "warning"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := lint("clippy::needless_return", "warning", plainChild(test.note))

			assert.Equal(t, []string{test.want}, levelsOf(t, input, converter.WithDefaultLevels(defaults)))
		})
	}
}

func TestDenyImpliedByWarningsFollowsTheDefaultOfAnErrorLint(t *testing.T) {
	input := lint("clippy::eq_op", "warning", plainChild("`-D clippy::eq-op` implied by `-D warnings`"))

	assert.Equal(t, []string{"error"}, levelsOf(t, input, converter.WithDefaultLevels(defaults)))
}

func TestTheLevelOfALintIsRememberedForItsLaterDiagnostics(t *testing.T) {
	input := lint("clippy::needless_return", "warning", noteChild("the lint level is defined here", "#![deny(clippy::needless_return)]", 9, 32)) +
		lint("clippy::needless_return", "warning") +
		lint("clippy::needless_return", "warning")

	assert.Equal(t, []string{"error", "error", "error"}, levelsOf(t, input, converter.WithDefaultLevels(defaults)))
}

func TestADiagnosticWithItsOwnNoteFollowsItAndNotTheOneBefore(t *testing.T) {
	input := lint("clippy::needless_return", "warning", noteChild("the lint level is defined here", "#![deny(clippy::needless_return)]", 9, 32)) +
		lint("clippy::needless_return", "warning", noteChild("the lint level is defined here", "#[warn(clippy::needless_return)]", 8, 31)) +
		lint("clippy::needless_return", "warning")

	assert.Equal(t, []string{"error", "warning", "warning"}, levelsOf(t, input, converter.WithDefaultLevels(defaults)))
}

func TestANoteMakesLevelsRightEvenWithoutDefaults(t *testing.T) {
	input := lint("clippy::needless_return", "warning", noteChild("the lint level is defined here", "#![deny(clippy::needless_return)]", 9, 32))

	assert.Equal(t, []string{"error"}, levelsOf(t, input))
}

func TestACompilerLintLevelIsRestoredToo(t *testing.T) {
	assert.Equal(t, []string{"error"}, levelsOf(t, lint("arithmetic_overflow", "warning"), converter.WithDefaultLevels(defaults)))
}

func TestAnErrorIsNeverLowered(t *testing.T) {
	assert.Equal(t, []string{"error"}, levelsOf(t, lint("clippy::needless_return", "error"), converter.WithDefaultLevels(defaults)))
}

const helpOutput = `
Available lint options:
    -W <foo>           Warn about <foo>


Lint checks provided by rustc:

                                                       name  default  meaning
                                                       ----  -------  -------
                                        unused-variables  warn     detect variables which are not used
                                     arithmetic-overflow  deny     arithmetic operation overflows
                                    absolute-paths-not-starting-with-crate  allow    fully qualified paths
                                           forbidden-lint  forbid   something

Lint groups provided by rustc:

                                                       name  sub-lints
                                                       ----  ---------
                                                   warnings  all lints that are set to issue warnings
                                                unused  unused-variables

Lint checks loaded by this crate:

                                    clippy::eq-op  deny     equal operands
                              clippy::needless-return  warn     unneeded return

Lint groups loaded by this crate:

                                   clippy::all  clippy::eq-op, clippy::needless-return
`

func TestParseLevelsReadsTheTablesOfTheDriver(t *testing.T) {
	levels := converter.ParseLevels(helpOutput)

	assert.Equal(t, converter.Levels{
		"unused_variables":        "warning",
		"arithmetic_overflow":     "error",
		"forbidden_lint":          "error",
		"clippy::eq_op":           "error",
		"clippy::needless_return": "warning",
	}, levels)
}

func driverScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "driver.sh")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755))
	return path
}

func convertWithDriver(t *testing.T, driver string, input string) (map[string]any, string) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "d.json")
	out := filepath.Join(dir, "o.sarif")
	require.NoError(t, os.WriteFile(in, []byte(input), 0o644))

	code := converter.Main([]string{"--in", in, "--out", out, "--clippy-driver", driver})

	require.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	return runOf(t, data), string(data)
}

func TestMainRestoresLevelsWithTheDefaultsOfTheDriver(t *testing.T) {
	driver := driverScript(t, "cat <<'EOF'\n"+helpOutput+"EOF\n")

	run, _ := convertWithDriver(t, driver, lint("clippy::eq_op", "warning"))

	assert.Equal(t, "error", run["results"].([]any)[0].(map[string]any)["level"])
	assert.Empty(t, noteTexts(invocationOf(t, run)))
}

func TestMainSaysSoWhenTheDriverCannotRun(t *testing.T) {
	run, _ := convertWithDriver(t, filepath.Join(t.TempDir(), "missing"), lint("clippy::eq_op", "warning"))

	assert.Equal(t, "warning", run["results"].([]any)[0].(map[string]any)["level"])
	notes := noteTexts(invocationOf(t, run))
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "warning: ")
	assert.Contains(t, notes[0], "default levels")
	assert.Equal(t, true, invocationOf(t, run)["executionSuccessful"])
}

func TestMainSaysSoWhenTheDriverPrintsNoLints(t *testing.T) {
	run, _ := convertWithDriver(t, driverScript(t, "echo nothing useful\n"), lint("clippy::eq_op", "warning"))

	notes := noteTexts(invocationOf(t, run))
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "no lints")
}

func TestMainSaysSoWhenTheDriverFails(t *testing.T) {
	run, _ := convertWithDriver(t, driverScript(t, "echo broken >&2\nexit 3\n"), lint("clippy::eq_op", "warning"))

	notes := noteTexts(invocationOf(t, run))
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "broken")
}
