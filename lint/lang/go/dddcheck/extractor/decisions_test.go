package extractor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func TestSQLThatDecidesIsRecordedWithItsLine(t *testing.T) {
	file := extractIn(t, "core/casefile/infrastructure/repository/repository.go", `package repository

const open = "SELECT id FROM casefiles WHERE state = 'incomplete'"

func Find() string {
	return `+"`"+`
		SELECT id
		FROM casefiles
		WHERE state <> 'closed'`+"`"+`
}

func Fragment() string {
	return "f.status = 'new'"
}
`)

	assert.Equal(t, []dddcheck.SQLDecisionReference{
		{Line: 3, Decision: "state = 'incomplete'"},
		{Line: 6, Decision: "state <> 'closed'"},
		{Line: 13, Decision: "f.status = 'new'"},
	}, file.SQLDecisions)
}

func TestWhatIsNotSQLThatDecidesIsNotRecorded(t *testing.T) {
	file := extractIn(t, "core/casefile/infrastructure/repository/repository.go", `package repository

import "fmt"

// SELECT id FROM casefiles WHERE state = 'incomplete'
const byState = "SELECT id FROM casefiles WHERE state = $1"

var failure = fmt.Errorf("the state = 'open' is not allowed")

const clause = "state = '" + "x"

func Join(parts []string) string { return strings.Join(parts, ", ") }
`)

	assert.Empty(t, file.SQLDecisions)
}
