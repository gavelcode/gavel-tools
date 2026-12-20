package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestCSS(t *testing.T) {
	assert.Equal(t, []int{2}, lines(nocomments.SyntaxCSS, "a { color: red }\n/* x\ny */\nb {}"))
	assert.Empty(t, lines(nocomments.SyntaxCSS, "a { content: \"/* no */\"; background: url('//cdn/x.png') }"))
	assert.Empty(t, lines(nocomments.SyntaxCSS, "@tailwind base;\n@import 'x';"))
}
