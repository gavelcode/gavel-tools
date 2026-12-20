package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestScript(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"line and block", "const a = 1\n// n\n/* b\nc */\nconst d = 2 // e", []int{2, 3, 5}},
		{"shebang", "#!/usr/bin/env node\nconst a = 1", []int{}},
		{"quoted slashes", "const u = 'http://x.test'; const v = \"//y\"", []int{}},
		{"escaped quote", "const s = 'it\\'s // fine'", []int{}},
		{"template hides slashes", "const t = `a // b ${x} /* c */`", []int{}},
		{"template expression is code", "const t = `a ${ f(/* c */ 1) } b`", []int{1}},
		{"nested template", "const t = `a ${ `nested // ${y}` } b`", []int{}},
		{"balanced braces in template", "const t = `${ {a: 1}.a } // x`\n// real", []int{2}},
		{"regex hides slashes", "const r = /\\/\\/ ['\"]/g", []int{}},
		{"regex in call", "if (/a\\/\\//.test(s)) {}", []int{}},
		{"regex class", "const r = /[/]/ // c", []int{1}},
		{"division", "const a = b / c / d", []int{}},
		{"division after paren", "const a = (b) / 2 / 3", []int{}},
		{"jsx apostrophe", "const a = <p>don't</p>\n// real", []int{2}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxScript, tc.source))
		})
	}
}

func TestJSONCommentsAreFound(t *testing.T) {
	assert.Equal(t, []int{2}, lines(nocomments.SyntaxJSON, "{\n  // c\n  \"a\": \"//b\"\n}"))
}
