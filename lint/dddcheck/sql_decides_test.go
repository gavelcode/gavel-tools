package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

const ruleD22 = "D22-sql-decides"

func TestSQLDecisionFindsWhatSQLDecidesWithAWrittenWord(t *testing.T) {
	cases := map[string]struct {
		sql  string
		want string
	}{
		"equals":              {"SELECT id FROM casefiles WHERE state = 'incomplete'", "state = 'incomplete'"},
		"different":           {"SELECT id FROM casefiles WHERE state <> 'incomplete'", "state <> 'incomplete'"},
		"not equal":           {"SELECT id FROM casefiles WHERE state != 'incomplete'", "state != 'incomplete'"},
		"qualified":           {"SELECT 1 FROM casefiles c WHERE c.state = 'done'", "c.state = 'done'"},
		"reversed":            {"SELECT 1 FROM casefiles WHERE 'done' = state", "state = 'done'"},
		"in list":             {"SELECT 1 FROM casefiles WHERE state IN ('open', 'late')", "state IN ('open', 'late')"},
		"not in list":         {"SELECT 1 FROM casefiles WHERE state NOT IN ('open')", "state NOT IN ('open')"},
		"lower case":          {"select 1 from casefiles where state = 'done'", "state = 'done'"},
		"update":              {"UPDATE casefiles SET n = 1 WHERE state = 'done'", "state = 'done'"},
		"delete":              {"DELETE FROM casefiles WHERE state = 'done'", "state = 'done'"},
		"function of column":  {"SELECT 1 FROM casefiles WHERE lower(state) = 'done'", "lower(state) = 'done'"},
		"cast":                {"SELECT 1 FROM casefiles WHERE state::text = 'done'", "state::text = 'done'"},
		"case":                {"SELECT CASE WHEN a > 0 THEN 1 ELSE 0 END FROM casefiles", "CASE ... END"},
		"case lower":          {"select case when a > 0 then 1 else 0 end from casefiles", "CASE ... END"},
		"case with the word":  {"SELECT CASE WHEN state = 'x' THEN 1 END FROM casefiles", "CASE ... END"},
		"fragment":            {"f.status = 'new'", "f.status = 'new'"},
		"fragment with and":   {" AND f.status = 'new'", "f.status = 'new'"},
		"fragment with where": {"WHERE state <> 'closed' AND owner = $1", "state <> 'closed'"},
		"fragment in":         {"status IN ('a', 'b')", "status IN ('a', 'b')"},
		"fragment parens":     {"(status = 'a' OR status = 'b')", "status = 'a'"},
		"with hyphen":         {"state = 'in-progress'", "state = 'in-progress'"},
		"with underscore":     {"state = 'in_progress'", "state = 'in_progress'"},
		"quoted column":       {`"state" = 'done'`, "state = 'done'"},
		"subquery in a set":   {"UPDATE casefiles SET n = (SELECT max(n) FROM other WHERE state = 'done') WHERE id = $1", "state = 'done'"},
		"after a set":         {"UPDATE casefiles SET n = 1 WHERE state = 'done' RETURNING id", "state = 'done'"},
		"with":                {"WITH recent AS (SELECT id FROM casefiles) SELECT id FROM recent WHERE state = 'done'", "state = 'done'"},
		"merge":               {"MERGE INTO casefiles USING staging ON casefiles.id = staging.id WHEN MATCHED AND staging.state = 'x' THEN DELETE", "staging.state = 'x'"},
		"insert select":       {"INSERT INTO casefiles SELECT * FROM staging WHERE state = 'x'", "state = 'x'"},
		"reversed qualified":  {"SELECT 1 FROM casefiles c WHERE 'done' = c.state", "c.state = 'done'"},
		"list with a marker":  {"SELECT 1 FROM casefiles WHERE state IN ('open', $1)", "state IN ('open', $1)"},
		"multi line":          {"SELECT id\n  FROM casefiles\n  WHERE state = 'done'", "state = 'done'"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, testCase.want, dddcheck.SQLDecision(testCase.sql))
		})
	}
}

func TestSQLDecisionLeavesWhatDoesNotDecideAlone(t *testing.T) {
	cases := map[string]string{
		"parameters":            "SELECT id FROM casefiles WHERE state = $1",
		"in parameters":         "SELECT id FROM casefiles WHERE state = ANY($1)",
		"placeholder":           "SELECT id FROM casefiles WHERE state = ?",
		"number":                "SELECT id FROM casefiles WHERE size = 3",
		"empty text":            "SELECT id FROM casefiles WHERE note = ''",
		"empty text in list":    "SELECT id FROM casefiles WHERE note IN ('')",
		"digits":                "SELECT id FROM casefiles WHERE version = '1'",
		"escape":                `SELECT replace(name, '\', '') FROM casefiles`,
		"separator":             "SELECT string_agg(name, ', ') FROM casefiles",
		"separator compared":    "SELECT id FROM casefiles WHERE sep = ','",
		"json path":             "SELECT id FROM casefiles WHERE data #>> '{a,b}' = '$.a.b'",
		"json arrow":            "SELECT id FROM casefiles WHERE data ->> 'name' IS NOT NULL",
		"like":                  "SELECT id FROM casefiles WHERE name LIKE 'a%'",
		"ordering":              "SELECT id FROM casefiles WHERE created > '2020-01-01'",
		"assignment in a list":  "UPDATE casefiles SET state = 'open', phase = 'late' WHERE id = $1",
		"insert values":         "INSERT INTO casefiles (state) VALUES ('open')",
		"conflict set":          "INSERT INTO casefiles (id) VALUES ($1) ON CONFLICT (id) DO UPDATE SET state = 'open'",
		"named argument":        "SELECT f(a => 'open') FROM casefiles",
		"update set":            "UPDATE casefiles SET state = 'open' WHERE id = $1",
		"two texts":             "SELECT id FROM casefiles WHERE 'a' = 'a'",
		"truncate":              "TRUNCATE casefiles",
		"expression compared":   "SELECT 1 FROM casefiles WHERE (a + b) = 'done'",
		"text in a list":        "SELECT 1 FROM casefiles WHERE 'a' IN ('b')",
		"unbalanced":            "SELECT 1 FROM casefiles WHERE a) = 'done'",
		"no condition":          "SELECT id FROM casefiles",
		"a word in a comment":   "SELECT id FROM casefiles -- state = 'open'\n WHERE id = $1",
		"a word in a block":     "SELECT id FROM casefiles /* state = 'open' */ WHERE id = $1",
		"a word in a text":      "SELECT 'state = ''open''' FROM casefiles",
		"prose":                 "the state = 'open' means the case is waiting",
		"prose starting select": "select a state = 'open' for me please",
		"prose with colon":      "note: state = 'open'",
		"error message":         "update failed: state = 'open'",
		"sentence":              "state = 'open' cannot be reached",
		"not sql":               "hello world",
		"empty":                 "",
		"case as a name":        `SELECT "case" FROM casefiles`,
		"case missing its end":  "SELECT CASE WHEN a THEN b FROM casefiles",
		"case without end":      "SELECT 1 FROM casefiles WHERE nocase = $1",
	}
	for name, sql := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, dddcheck.SQLDecision(sql))
		})
	}
}

func decidingFile(filePath string, line int, decision string) dddcheck.File {
	return dddcheck.File{Path: filePath, SQLDecisions: []dddcheck.SQLDecisionReference{{Line: line, Decision: decision}}}
}

func TestD22AnInfrastructureLiteralThatDecidesIsReportedWithWhatToDo(t *testing.T) {
	file := decidingFile("core/casefile/infrastructure/repository/repository.go", 31, "state = 'incomplete'")

	found := ruleFindings(dddcheckFindings(contextConfig(), file), ruleD22)

	require.Len(t, found, 1)
	assert.Equal(t, 31, found[0].Line)
	assert.Equal(t, "state = 'incomplete'", found[0].Symbol)
	assert.Contains(t, found[0].Message, "parameters")
	assert.Contains(t, found[0].Message, "domain")
}

func TestD22OnlyInfrastructureIsChecked(t *testing.T) {
	for _, filePath := range []string{
		"core/casefile/domain/aggregates/casefile/casefile.go",
		"core/casefile/application/open/handler.go",
		"core/casefile/userinterface/api/handler.go",
		"core/platform/database/testkit.go",
	} {
		assert.Empty(t, ruleFindings(dddcheckFindings(contextConfig(), decidingFile(filePath, 3, "a = 'b'")), ruleD22), filePath)
	}
}

func TestD22IsOffWithoutTheInfrastructureLayerAndCanBeDisabledOrAllowed(t *testing.T) {
	file := decidingFile("core/casefile/infrastructure/repository/repository.go", 31, "state = 'incomplete'")
	withoutLayer := contextConfig()
	withoutLayer.Infrastructure = nil
	disabled := contextConfig()
	disabled.Disable = []string{ruleD22}

	assert.Empty(t, ruleFindings(dddcheckFindings(withoutLayer, file), ruleD22))
	assert.Empty(t, ruleFindings(dddcheckFindings(disabled, file), ruleD22))
	assert.Empty(t, ruleFindings(dddcheckFindings(allowing(ruleD22, "core/casefile/infrastructure/repository", "state = 'incomplete'"), file), ruleD22))
}
