package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestDockerfile(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"comment line", "FROM a\n# note\nRUN b", []int{2}},
		{"indented comment line", "FROM a\n  # note", []int{2}},
		{"hash inside an instruction is text", "RUN echo a # b\nENV C=#d", []int{}},
		{"syntax directive", "# syntax=docker/dockerfile:1\nFROM a", []int{}},
		{"escape directive", "# escape=`\nFROM a", []int{}},
		{"check directive", "# syntax=docker/dockerfile:1\n# check=skip=all\nFROM a", []int{}},
		{"directive after a comment is a comment", "# note\n# syntax=docker/dockerfile:1\nFROM a", []int{1, 2}},
		{"directive after an instruction is a comment", "FROM a\n# syntax=docker/dockerfile:1", []int{2}},
		{"plain comment first", "# note\nFROM a", []int{1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxDockerfile, tc.source))
		})
	}
}
