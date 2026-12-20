package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestPython(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"full line and trailing", "# a\nx = 1 # b\ny = 2", []int{1, 2}},
		{"shebang on first line", "#!/usr/bin/env python3\nx = 1", []int{}},
		{"shebang only on first line", "x = 1\n#!/usr/bin/env python3", []int{2}},
		{"hash in strings", "a = \"x # y\"\nb = 'x # y'", []int{}},
		{"escaped quote", "a = \"x \\\" # y\"", []int{}},
		{"triple double quoted", "a = \"\"\"\n# x\n\"\"\"\n# real", []int{4}},
		{"triple single quoted", "a = '''\n# x\n'''\n# real", []int{4}},
		{"docstring", "def f():\n    \"\"\"Doc # not.\n\n    more\n    \"\"\"\n    return 1  # real", []int{6}},
		{"raw prefix", "a = r\"\\\" # x\"\nb = r'#'", []int{}},
		{"bytes prefix", "a = b'# x'\nb = rb\"# y\"\nc = Br'# z'", []int{}},
		{"f prefix", "a = f\"{x} # y\"\nb = rf'#{x}'", []int{}},
		{"unicode prefix", "a = u'# x'", []int{}},
		{"triple with prefix", "a = rb\"\"\"\n# x\n\"\"\"\n# real", []int{4}},
		{"quote inside other quote", "a = \"it's # x\"\nb = 'say \"# y\"'", []int{}},
		{"empty strings", "a = ''\nb = \"\" # real", []int{2}},
		{"line continuation in string", "a = 'x\\\n# y'\n# real", []int{3}},
		{"f-string hides hash", "a = f\"x # {y}\"", []int{}},
		{"hash inside a replacement field", "a = f\"{x # y}\"\n# real", []int{2}},
		{"same quote reused in a field", "a = f\"{d[\"k\"]} # x\" # real", []int{1}},
		{"nested f-string", "a = f\"{f\"{x}\"} # x\"\n# real", []int{2}},
		{"escaped braces", "a = f\"{{ # }}\" # real", []int{1}},
		{"format spec with nested field", "a = f\"{x:{w}} # y\"\n# real", []int{2}},
		{"triple quoted f-string with hash in field", "a = f\"\"\"\n{x # y\n}\n\"\"\"\n# real", []int{5}},
		{"rf prefix", "a = rf'{x} # y'\nb = Fr\"# z\"", []int{}},
		{"string in field containing brace", "a = f\"{'}'} # x\"\n# real", []int{2}},
		{"hash string inside a field", "a = f\"{\"#\"}\"\n# real", []int{2}},
		{"hash in nested f-string", "a = f\"{f\"#{x}\"}\"\n# real", []int{2}},
		{"decorator", "@property\ndef f(): pass", []int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxPython, tc.source))
		})
	}
}
