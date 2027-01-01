package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestRust(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"line comment", "let a = 1;\n// note\nlet b = 2;", []int{2}},
		{"doc comments", "//! crate\n/// item\nfn f() {}", []int{1, 2}},
		{"nested block comments", "/* a /* b */ still */ let x = 1;\n/* y */", []int{1, 2}},
		{"slashes in string", `let url = "https://example.com";`, []int{}},
		{"escaped quote", `let s = "a \" // not a comment";`, []int{}},
		{"raw string", "let s = r#\"a \" // b\"#;", []int{}},
		{"raw byte string", "let s = br##\"x \"# // y\"##;", []int{}},
		{"multiline string", "let s = \"a\n// inside\nb\";\n// real", []int{4}},
		{"char quote", "let q = '\"'; // c", []int{1}},
		{"escaped char quote", "let q = '\\'';", []int{}},
		{"slash chars", "let c = '/'; let d = '/';", []int{}},
		{"lifetimes", "fn f<'a>(x: &'a str) {} // c", []int{1}},
		{"identifier ending in r", "let bar = 1; // c\nlet s = \"x\";", []int{1}},
		{"attributes", "#[derive(Debug)]\n#![allow(dead_code)]\nstruct A;", []int{}},
		{"byte char quote", "let q = b'\"'; // c", []int{1}},
		{"backslash char", "let q = '\\\\'; // c", []int{1}},
		{"unicode escape char", "let q = '\\u{1F600}'; // c", []int{1}},
		{"quote char near lifetimes", "fn f<'a>(x: &'a str) -> char { '\"' } // c", []int{1}},
		{"lifetime then string", "let s: &'static str = \"// no\"; // yes", []int{1}},
		{"loop label", "'a: loop { break 'a; } // c", []int{1}},
		{"c string", "let s = c\"//\"; // c", []int{1}},
		{"raw c string", "let s = cr#\"//\"#; // c", []int{1}},
		{"raw identifier", "let r#type = 1; // c", []int{1}},
		{"raw identifier before string", "let r#r = \"//\";", []int{}},
		{"block comment with slash star slash", "/*/ still */ let x = 1; // c", []int{1, 1}},
		{"slashes in macro call", "println!(\"// {}\", 1);", []int{}},
		{"comment inside macro call", "vec![1, // one\n 2];", []int{1}},
		{"unterminated string", "let s = \"abc\n// inside", []int{}},
		{"unterminated block comment", "let a = 1;\n/* open\nstill", []int{2}},
		{"crlf line endings", "let a = 1;\r\n// note\r\nlet b = 2;\r\n", []int{2}},
		{"crlf in block comment", "/* a\r\nb */\r\nlet x = 1;", []int{1}},
		{"division", "let a = b / c / d;", []int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxRust, tc.source))
		})
	}
}

func TestRustTrailingCommentColumn(t *testing.T) {
	findings := nocomments.Find(nocomments.SyntaxRust, "let a = 1; // note")
	assert.Equal(t, []nocomments.Finding{{Line: 1, Column: 12}}, findings)
}
