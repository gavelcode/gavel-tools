package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestTOML(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"full line and trailing", "# a\n[p]\nname = \"x\" # b", []int{1, 3}},
		{"hash in strings", "a = \"x # y\"\nb = 'x # y'\nc = \"\\\" # z\"", []int{}},
		{"multiline basic", "a = \"\"\"\n# inside\n\"\"\"\n# real", []int{4}},
		{"multiline literal", "a = '''\n# inside\n'''\n# real", []int{4}},
		{"quoted keys", "\"a#b\" = 1", []int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxTOML, tc.source))
		})
	}
}
