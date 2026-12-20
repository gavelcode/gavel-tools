package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestGo(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"line comment", "package a\n// note\nvar x = 1", []int{2}},
		{"trailing comment column", "package a\nvar x = 1 // note", []int{2}},
		{"block comment", "package a\n/* a\nb */\nvar x = 1", []int{2}},
		{"block comments do not nest", "package a\n/* a /* b */ var x = 1 // c", []int{2, 2}},
		{"slashes in string", "package a\nvar u = \"http://x.test\"", []int{}},
		{"escaped quote", "package a\nvar s = \"a \\\" // b\"", []int{}},
		{"raw string", "package a\nvar s = `a // b\n/* c */\n`\n// real", []int{5}},
		{"rune quote", "package a\nvar q = '\"' // c", []int{2}},
		{"escaped rune quote", "package a\nvar q = '\\''\nvar r = '/'", []int{}},
		{"division", "package a\nvar d = a / b / c", []int{}},
		{"build directive", "//go:build linux\n\npackage a", []int{}},
		{"embed directive", "package a\n//go:embed x.txt\nvar x string", []int{}},
		{"generate directive", "package a\n//go:generate stringer -type=X", []int{}},
		{"noinline directive", "package a\n//go:noinline\nfunc f() {}", []int{}},
		{"line directive", "package a\n//line foo.go:10\nvar x = 1", []int{}},
		{"export directive", "package a\n//export Foo\nfunc Foo() {}", []int{}},
		{"legacy build constraint", "// +build linux\n\npackage a", []int{}},
		{"spaced go directive is a comment", "package a\n// go:build linux", []int{2}},
		{"nolint is a comment", "package a\n//nolint:errcheck\nvar x = 1", []int{2}},
		{"plain comment next to directive", "//go:build linux\n// real\npackage a", []int{2}},
		{"cgo preamble block", "package a\n\n/*\n#include <stdio.h>\n*/\nimport \"C\"", []int{}},
		{"cgo preamble lines", "package a\n\n// #include <stdio.h>\n// #define X 1\nimport \"C\"", []int{}},
		{"detached comment before import C", "package a\n\n// note\n\nimport \"C\"", []int{3}},
		{"comment before other import", "package a\n\n// note\nimport \"fmt\"", []int{3}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxGo, tc.source))
		})
	}
}

func TestGoTrailingCommentColumn(t *testing.T) {
	findings := nocomments.Find(nocomments.SyntaxGo, "package a\nvar x = 1 // note")
	assert.Equal(t, []nocomments.Finding{{Line: 2, Column: 11}}, findings)
}

func TestGoMod(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"line comment", "module x\n// note\ngo 1.25", []int{2}},
		{"indirect marker is written by tooling", "require a v1 // indirect", []int{}},
		{"indirect marker with extra text", "require a v1 // indirect foo", []int{1}},
		{"indirect marker on its own line", "// indirect\nrequire a v1", []int{1}},
		{"other trailing comment", "require a v1 // pinned", []int{1}},
		{"indirect marker inside a require block", "require (\n\ta v1 // indirect\n\t// note\n)", []int{3}},
		{"slashes in quoted path", "require \"a//b\" v1\nreplace `c//d` => ./e", []int{}},
		{"block markers are not comments", "module a/*b*/c", []int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxGoMod, tc.source))
		})
	}
}
