package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestYAML(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"full line and trailing", "# a\nkey: value # b\nother: 1", []int{1, 2}},
		{"hash without preceding space", "url: http://x.test/#anchor\ncolor: a#b", []int{}},
		{"quoted scalars", "a: \"x # y\"\nb: 'x # y'\nc: 'it''s # z'", []int{}},
		{"apostrophe in plain scalar", "a: don't # c\nb: 1", []int{1}},
		{"multiline double quoted", "a: \"x\n  # y\"\n# real", []int{3}},
		{"block scalar until dedent", "a: |\n  # text\n  more # text\nb: 1 # real", []int{4}},
		{"folded with indicators and blank lines", "a: >-\n  # text\n\n  more\n# real", []int{5}},
		{"block scalar in sequence item", "- a: |\n    # text\n  b: x # real", []int{3}},
		{"dashes and document markers", "---\n- a\n- b\n", []int{}},
		{"flow collections", "a: [\"#x\", 'y'] # real", []int{1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxYAML, tc.source))
		})
	}
}
