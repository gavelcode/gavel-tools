package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestStarlark(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"full line and trailing", "# a\nx = 1 # b\ny = 2", []int{1, 2}},
		{"hash in strings", "a = \"x # y\"\nb = 'x # y'\nc = r\"#\"", []int{}},
		{"triple quoted", "a = \"\"\"\n# x\n\"\"\"\n# real", []int{4}},
		{"escaped quote", "a = \"x \\\" # y\"", []int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxStarlark, tc.source))
		})
	}
}

func TestBazelrc(t *testing.T) {
	assert.Equal(t, []int{1, 2}, lines(nocomments.SyntaxBazelrc, "# a\ncommon --x=1 # b\ncommon --y=a#b"))
	assert.Empty(t, lines(nocomments.SyntaxBazelrc, "test --env=\"A # B\""))
}

func TestShell(t *testing.T) {
	assert.Equal(t, []int{2, 5},
		lines(nocomments.SyntaxShell, "#!/bin/bash\necho a # b\necho $#\necho ${#x}\ncd x; # c"))
	assert.Equal(t, []int{2}, lines(nocomments.SyntaxShell, "echo a\n#!/bin/bash"))
	assert.Empty(t,
		lines(nocomments.SyntaxShell, "echo \"a # b\" 'c # d' e\\#f\nprintf '%s\n' \"multi\n# line\""))
}

func TestGitignore(t *testing.T) {
	assert.Equal(t, []int{1}, lines(nocomments.SyntaxGitignore, "# a\n\\#file\nfoo # not a comment\n"))
}
