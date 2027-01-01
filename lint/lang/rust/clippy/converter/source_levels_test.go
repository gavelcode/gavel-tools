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

func writeSource(t *testing.T, source string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lib.rs")
	require.NoError(t, os.WriteFile(path, []byte(source), 0o644))
	return path
}

func definedAt(file string, line, column int, lineText string, highlightStart int) string {
	encoded, _ := json.Marshal(lineText)
	return `{"message":"the lint level is defined here","level":"note","spans":[{"file_name":` + quote(file) + `,"line_start":` + itoa(line) + `,"line_end":` + itoa(line) + `,"column_start":` + itoa(column) + `,"column_end":` + itoa(column+5) + `,"is_primary":true,"text":[{"text":` + string(encoded) + `,"highlight_start":` + itoa(highlightStart) + `,"highlight_end":` + itoa(highlightStart+5) + `}]}],"children":[]}`
}

func notesOf(t *testing.T, input string, options ...converter.Option) []string {
	t.Helper()
	sarif, err := converter.Convert([]byte(input), "", options...)
	require.NoError(t, err)
	var notes []string
	raw, _ := invocationOf(t, runOf(t, sarif))["toolExecutionNotifications"].([]any)
	for _, note := range raw {
		notes = append(notes, note.(map[string]any)["message"].(map[string]any)["text"].(string))
	}
	return notes
}

func TestTheLevelOfAnAttributeSpreadOverSeveralLinesIsRead(t *testing.T) {
	tests := []struct {
		name   string
		source string
		line   int
		text   string
		start  int
		want   string
	}{
		{"deny", "#![deny(\n    clippy::needless_return,\n    clippy::len_zero,\n)]\n", 2, "    clippy::needless_return,", 5, "error"},
		{"the second lint of the list", "#![deny(\n    clippy::len_zero,\n    clippy::needless_return,\n)]\n", 3, "    clippy::needless_return,", 5, "error"},
		{"warn", "#![warn(\n    clippy::needless_return,\n)]\n", 2, "    clippy::needless_return,", 5, "warning"},
		{"conditional attribute", "#![cfg_attr(\n    all(),\n    deny(\n        clippy::needless_return,\n    ),\n)]\n", 4, "        clippy::needless_return,", 9, "error"},
		{"conditional attribute on one line", "#![cfg_attr(all(), deny(clippy::needless_return))]\n", 1, "#![cfg_attr(all(), deny(clippy::needless_return))]", 25, "error"},
		{"reason with a parenthesis after the lint", "#[deny(\n    clippy::needless_return,\n    reason = \"a ( b\"\n)]\nfn f() {}\n", 2, "    clippy::needless_return,", 5, "error"},
		{"reason with a parenthesis on one line", "#[deny(clippy::needless_return, reason = \"a ( b\")]\n", 1, "#[deny(clippy::needless_return, reason = \"a ( b\")]", 8, "error"},
		{"reason that looks like an attribute", "#[deny(\n    reason = \"see #[warn(x)] and ) \",\n    clippy::needless_return\n)]\n", 3, "    clippy::needless_return", 5, "error"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			file := writeSource(t, test.source)
			input := lint("clippy::needless_return", "warning", definedAt(file, test.line, test.start, test.text, test.start))

			assert.Equal(t, []string{test.want}, levelsOf(t, input, converter.WithDefaultLevels(defaults)))
			assert.Empty(t, notesOf(t, input, converter.WithDefaultLevels(defaults)))
		})
	}
}

func TestAnInnerWarnAndAnOuterDenyOfTheSameLintEachKeepTheirLevel(t *testing.T) {
	source := "#![warn(\n    clippy::needless_return,\n)]\nfn a() {}\n#[deny(\n    clippy::needless_return,\n)]\nfn b() {}\n"
	file := writeSource(t, source)
	input := lint("clippy::needless_return", "warning", definedAt(file, 2, 5, "    clippy::needless_return,", 5)) +
		lint("clippy::needless_return", "warning", definedAt(file, 6, 5, "    clippy::needless_return,", 5))

	assert.Equal(t, []string{"warning", "error"}, levelsOf(t, input, converter.WithDefaultLevels(defaults)))
}

func TestALevelThatCannotBeReadKeepsTheDefaultAndSaysSo(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone.rs")
	plain := writeSource(t, "fn f() {\n    let x = 1;\n}\n")
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"file that cannot be read", lint("clippy::eq_op", "warning", definedAt(missing, 2, 5, "    clippy::eq_op,", 5)), "error"},
		{"position without an attribute", lint("clippy::eq_op", "warning", definedAt(plain, 2, 9, "    let x = 1;", 9)), "error"},
		{"position after an unrelated attribute", lint("clippy::eq_op", "warning", definedAt(writeSource(t, "#[derive(Debug)]\nstruct S {\n    x: i32,\n}\n"), 3, 5, "    x: i32,", 5)), "error"},
		{"column after the end of the line", lint("clippy::eq_op", "warning", definedAt(plain, 1, 40, "fn f() {", 40)), "error"},
		{"position after the end of the file", lint("clippy::eq_op", "warning", definedAt(plain, 99, 1, "x", 1)), "error"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, []string{test.want}, levelsOf(t, test.input, converter.WithDefaultLevels(defaults)))
			notes := notesOf(t, test.input, converter.WithDefaultLevels(defaults))
			require.Len(t, notes, 1)
			assert.Contains(t, notes[0], "could not tell the level of 1 lint(s) from the code")
			assert.Contains(t, notes[0], "the default level of each was kept")
		})
	}
}

func TestALevelThatCannotBeReadKeepsTheLevelReportedWhenThereIsNoDefault(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone.rs")
	input := lint("clippy::unknown_lint", "warning", definedAt(missing, 2, 5, "    x,", 5))

	assert.Equal(t, []string{"warning"}, levelsOf(t, input))
	assert.True(t, strings.Contains(strings.Join(notesOf(t, input), " "), "gone.rs"))
}
