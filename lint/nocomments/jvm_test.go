package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestJava(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"line comment", "int a = 1;\n// note\nint b = 2;", []int{2}},
		{"block and javadoc", "/** doc */\nclass A {}\n/* b\nc */", []int{1, 3}},
		{"block comments do not nest", "/* a /* b */ int x = 1; // c", []int{1, 1}},
		{"slashes in string", "String u = \"http://x.test\";", []int{}},
		{"escaped quote", "String s = \"a \\\" // b\";", []int{}},
		{"char literal quote", "char q = '\"'; // c", []int{1}},
		{"escaped char quote", "char q = '\\''; char s = '/';", []int{}},
		{"text block", "String s = \"\"\"\n  // inside\n  /* x */\n  \"\"\";\n// real", []int{5}},
		{"text block escaped quotes", "String s = \"\"\"\n  a \\\"\"\" // inside\n  \"\"\";\n// real", []int{4}},
		{"annotation", "@Override\nvoid f() {}", []int{}},
		{"division", "int d = a / b / c;", []int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxJava, tc.source))
		})
	}
}

func TestKotlin(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"line comment", "val a = 1\n// note\nval b = 2", []int{2}},
		{"kdoc", "/** doc */\nclass A", []int{1}},
		{"block comments nest", "/* a /* b */ still */ val x = 1\n/* y */", []int{1, 2}},
		{"slashes in string", "val u = \"http://x.test\"", []int{}},
		{"char literal", "val q = '\"' // c", []int{1}},
		{"raw string", "val s = \"\"\"\n  // inside\n  \\\" /* x */\n  \"\"\"\n// real", []int{5}},
		{"raw string with trailing quote", "val s = \"\"\"a\"\"\"\"\n// real", []int{2}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxKotlin, tc.source))
		})
	}
}
