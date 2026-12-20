package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestHTML(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"html comment", "<p>a</p>\n<!-- b\nc -->\n<p/>", []int{2}},
		{"marker in attribute", "<a title=\"<!-- x -->\">t</a>", []int{}},
		{"inline script", "<p/>\n<script>\nlet a = 1 // c\n</script>", []int{3}},
		{"inline style", "<style>\n/* c */\n</style>", []int{2}},
		{"string in script", "<script>let u = '//x'</script>", []int{}},
		{"external script", "<script type=\"module\" src=\"/a.js\"></script>", []int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxHTML, tc.source))
		})
	}
}
