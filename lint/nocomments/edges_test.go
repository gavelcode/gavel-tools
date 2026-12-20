package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestScannerEdgeCases(t *testing.T) {
	tests := []struct {
		name   string
		syntax nocomments.Syntax
		source string
		want   []int
	}{
		{"css escaped quote in string", nocomments.SyntaxCSS, "a { content: \"a\\\"b\" } /* c */", []int{1}},
		{"css unterminated comment", nocomments.SyntaxCSS, "a {}\n/* open", []int{2}},
		{"css string ends at newline", nocomments.SyntaxCSS, "a { content: 'x\n} /* c */", []int{2}},

		{"go string ends at newline", nocomments.SyntaxGo, "package a\nvar s = \"abc\n// real", []int{3}},
		{"go unterminated string at eof", nocomments.SyntaxGo, "package a\nvar s = \"abc", []int{}},
		{"go multi character rune escape", nocomments.SyntaxGo, "package a\nvar r = '\\x41' // c", []int{2}},
		{"go unterminated rune at eof", nocomments.SyntaxGo, "package a\nvar r = 'a", []int{}},
		{"go unterminated block comment", nocomments.SyntaxGo, "package a\n/* open", []int{2}},
		{"go unterminated raw string", nocomments.SyntaxGo, "package a\nvar s = `abc\n// inside", []int{}},
		{"go indented comment group before import C", nocomments.SyntaxGo, "package a\n\n// #include <a.h>\n\t// #define X 1\nimport \"C\"", []int{}},
		{"go file without a package clause", nocomments.SyntaxGo, "// note\nvar x = 1", []int{1}},
		{"gomod unterminated quote", nocomments.SyntaxGoMod, "require \"a\n// real", []int{2}},

		{"html unterminated comment", nocomments.SyntaxHTML, "<p/>\n<!-- open", []int{2}},
		{"html unterminated tag", nocomments.SyntaxHTML, "<a href=\"x", []int{}},
		{"html script without closing tag", nocomments.SyntaxHTML, "<script>\nlet a = 1 // c", []int{2}},
		{"html uppercase tag name", nocomments.SyntaxHTML, "<STYLE>\n/* c */\n</style>", []int{2}},

		{"java unterminated text block", nocomments.SyntaxJava, "String s = \"\"\"\n// inside", []int{}},
		{"java unterminated block comment", nocomments.SyntaxJava, "int a;\n/* open", []int{2}},
		{"kotlin unterminated nested comment", nocomments.SyntaxKotlin, "/* a /* b */\nval x = 1", []int{1}},
		{"kotlin unterminated raw string", nocomments.SyntaxKotlin, "val s = \"\"\"abc", []int{}},
		{"java string ends at newline", nocomments.SyntaxJava, "String s = \"abc\n// real", []int{2}},

		{"python single line f-string ends at newline", nocomments.SyntaxPython, "a = f\"abc\n# real", []int{2}},
		{"python unterminated f-string at eof", nocomments.SyntaxPython, "a = f\"abc", []int{}},
		{"python unterminated replacement field at eof", nocomments.SyntaxPython, "a = f\"{x", []int{}},
		{"python unterminated triple string", nocomments.SyntaxPython, "a = \"\"\"abc\n# inside", []int{}},
		{"python name ending in f is not an f-string", nocomments.SyntaxPython, "buf = 'x # y'\nuf = 1 # real", []int{2}},
		{"python name ending in rb is not an f-string", nocomments.SyntaxPython, "x = rb'# a' # real", []int{1}},

		{"rust unterminated string", nocomments.SyntaxRust, "let s = \"abc", []int{}},
		{"rust unterminated raw string", nocomments.SyntaxRust, "let s = r#\"abc \" // x", []int{}},
		{"rust unterminated block comment", nocomments.SyntaxRust, "/* a /* b */", []int{1}},
		{"rust byte string", nocomments.SyntaxRust, "let s = b\"// x\"; // c", []int{1}},
		{"rust c string", nocomments.SyntaxRust, "let s = c\"// x\"; // c", []int{1}},
		{"rust byte char", nocomments.SyntaxRust, "let c = b'\"'; // c", []int{1}},
		{"rust escaped char literal", nocomments.SyntaxRust, "let c = '\\n'; // c", []int{1}},
		{"rust unterminated escaped char", nocomments.SyntaxRust, "let c = '\\n", []int{}},
		{"rust raw identifier prefix without quote", nocomments.SyntaxRust, "let r = 1; // c", []int{1}},

		{"script keyword before regex", nocomments.SyntaxScript, "return /a\\/b/.test(s) // c", []int{1}},
		{"script unterminated string", nocomments.SyntaxScript, "const s = 'abc", []int{}},
		{"script string ends at newline", nocomments.SyntaxScript, "const s = 'abc\n// real", []int{2}},
		{"script regex ends at newline", nocomments.SyntaxScript, "const r = /abc\n// real", []int{2}},
		{"script unterminated regex", nocomments.SyntaxScript, "const r = /abc", []int{}},
		{"script escaped backtick", nocomments.SyntaxScript, "const t = `a \\` // b`\n// real", []int{2}},
		{"script unterminated template", nocomments.SyntaxScript, "const t = `abc // x", []int{}},
		{"script unmatched closing brace", nocomments.SyntaxScript, "}\n// real", []int{2}},
		{"script unterminated block comment", nocomments.SyntaxScript, "a\n/* open", []int{2}},

		{"shell escaped quote in double quotes", nocomments.SyntaxShell, "echo \"a \\\" # b\"\n# real", []int{2}},
		{"shell escaped hash", nocomments.SyntaxShell, "echo a\\#b", []int{}},
		{"shell hash after semicolon", nocomments.SyntaxShell, "a;# c", []int{1}},

		{"bazelrc quote ends at newline", nocomments.SyntaxBazelrc, "a \"b\n# real", []int{2}},

		{"sql unterminated string", nocomments.SyntaxSQL, "select 'abc -- x", []int{}},
		{"sql doubled double quote", nocomments.SyntaxSQL, "select \"a\"\"--b\" -- real", []int{1}},
		{"sql positional parameter", nocomments.SyntaxSQL, "select $1 -- c", []int{1}},
		{"sql unterminated dollar quote", nocomments.SyntaxSQL, "do $$ abc -- x", []int{}},
		{"sql lone dollar", nocomments.SyntaxSQL, "select $ -- c", []int{1}},
		{"sql unterminated nested comment", nocomments.SyntaxSQL, "/* a /* b */", []int{1}},

		{"starlark single quote ends at newline", nocomments.SyntaxStarlark, "a = 'abc\n# real", []int{2}},
		{"starlark unterminated string", nocomments.SyntaxStarlark, "a = \"abc", []int{}},
		{"python single quote ends at newline", nocomments.SyntaxPython, "a = 'abc\n# real", []int{2}},

		{"toml basic string ends at newline", nocomments.SyntaxTOML, "a = \"abc\n# real", []int{2}},
		{"toml unterminated multiline string", nocomments.SyntaxTOML, "a = \"\"\"abc\n# x", []int{}},
		{"toml literal string has no escapes", nocomments.SyntaxTOML, "a = 'x\\' # real", []int{1}},

		{"yaml escaped quote in double quoted scalar", nocomments.SyntaxYAML, "a: \"x\\\" # y\" # real", []int{1}},
		{"yaml block scalar on a bare sequence item", nocomments.SyntaxYAML, "- |\n  # text\n# real", []int{3}},
		{"yaml nested sequence block scalar", nocomments.SyntaxYAML, "- - |\n    # text\n# real", []int{3}},
		{"yaml block indicator lookalike", nocomments.SyntaxYAML, "a: |x\n# real", []int{2}},
		{"yaml indicator with chomping and digit", nocomments.SyntaxYAML, "a: |2-\n    # text\nb: 1 # real", []int{3}},
		{"yaml empty line is not an indicator", nocomments.SyntaxYAML, "\n# real", []int{2}},
		{"yaml quote after colon without space", nocomments.SyntaxYAML, "a:'x # y'", []int{1}},
		{"yaml question mark key quote", nocomments.SyntaxYAML, "? 'a # b'\n# real", []int{2}},
		{"yaml unterminated quote at eof", nocomments.SyntaxYAML, "a: 'x # y", []int{}},

		{"gitignore hash not at line start", nocomments.SyntaxGitignore, "a\n #b", []int{}},
		{"dockerfile crlf directive", nocomments.SyntaxDockerfile, "# syntax=x\r\nFROM a\r\n# note\r\n", []int{3}},
		{"dockerfile unterminated last line", nocomments.SyntaxDockerfile, "FROM a\n# note", []int{2}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(tc.syntax, tc.source))
		})
	}
}
