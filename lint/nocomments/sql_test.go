package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestSQL(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []int
	}{
		{"line and block", "select 1; -- a\n/* b\nc */\nselect 2;", []int{1, 2}},
		{"dashes in strings", "insert into t values ('a -- b', 'it''s -- c');", []int{}},
		{"quoted identifiers", "select \"a--b\" from t;", []int{}},
		{"dollar quoted function", "create function f() as $$ select '--'; /* x */ $$;", []int{}},
		{"dollar quoted tag", "do $body$ -- x\n$body$;", []int{}},
		{"minus signs", "select 1 - -1;", []int{}},
		{"nested blocks", "/* a /* b */ c */ select 1;\n-- real", []int{1, 2}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, lines(nocomments.SyntaxSQL, tc.source))
		})
	}
}
