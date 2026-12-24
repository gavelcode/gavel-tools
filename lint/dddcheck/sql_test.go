package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func TestTablesNamedFindsTheTablesAStatementTouches(t *testing.T) {
	cases := map[string]struct {
		sql  string
		want []string
	}{
		"select":              {"SELECT id, name FROM casefiles WHERE id = $1", []string{"casefiles"}},
		"lower case":          {"select id from casefiles where id = $1", []string{"casefiles"}},
		"join":                {"SELECT c.id FROM casefiles c JOIN evidences e ON e.casefile_id = c.id", []string{"casefiles", "evidences"}},
		"left outer join":     {"SELECT 1 FROM a LEFT OUTER JOIN b ON a.x = b.x", []string{"a", "b"}},
		"insert":              {"INSERT INTO casefiles (id, name) VALUES ($1, $2)", []string{"casefiles"}},
		"update":              {"UPDATE casefiles SET name = $1 WHERE id = $2", []string{"casefiles"}},
		"update with alias":   {"UPDATE casefiles AS c SET name = $1", []string{"casefiles"}},
		"delete":              {"DELETE FROM casefiles WHERE id = $1", []string{"casefiles"}},
		"delete using":        {"DELETE FROM casefiles USING evidences WHERE evidences.casefile_id = casefiles.id", []string{"casefiles", "evidences"}},
		"merge":               {"MERGE INTO casefiles USING staging ON casefiles.id = staging.id", []string{"casefiles", "staging"}},
		"truncate":            {"TRUNCATE TABLE casefiles", []string{"casefiles"}},
		"comma list":          {"SELECT 1 FROM a, b WHERE a.x = b.x", []string{"a", "b"}},
		"comma list aliases":  {"SELECT 1 FROM a x, b AS y WHERE x.i = y.i", []string{"a", "b"}},
		"schema qualified":    {"SELECT 1 FROM audit.events", []string{"audit.events"}},
		"public schema":       {"SELECT 1 FROM public.casefiles", []string{"casefiles"}},
		"quoted":              {`SELECT 1 FROM "Casefiles"`, []string{"casefiles"}},
		"quoted and schema":   {`SELECT 1 FROM "audit"."Events"`, []string{"audit.events"}},
		"with clause body":    {"WITH recent AS (SELECT id FROM casefiles) SELECT id FROM recent", []string{"casefiles"}},
		"two ctes":            {"WITH a AS (SELECT 1 FROM t1), b AS (SELECT 1 FROM a) SELECT * FROM b JOIN t2 ON true", []string{"t1", "t2"}},
		"subquery":            {"SELECT * FROM (SELECT id FROM casefiles) AS s", []string{"casefiles"}},
		"only":                {"SELECT 1 FROM ONLY casefiles", []string{"casefiles"}},
		"lateral subquery":    {"SELECT 1 FROM a, LATERAL (SELECT 1 FROM b WHERE b.x = a.x) l", []string{"a", "b"}},
		"on conflict":         {"INSERT INTO a (id) VALUES ($1) ON CONFLICT (id) DO UPDATE SET id = EXCLUDED.id", []string{"a"}},
		"fragment from":       {" FROM casefiles WHERE id = $1", []string{"casefiles"}},
		"fragment join":       {" JOIN evidences e ON e.casefile_id = c.id", []string{"evidences"}},
		"multi line":          {"SELECT id\n  FROM casefiles\n  WHERE id = $1", []string{"casefiles"}},
		"line comment":        {"-- list\nSELECT 1 FROM casefiles", []string{"casefiles"}},
		"for update skip":     {"SELECT 1 FROM casefiles WHERE id = $1 FOR UPDATE SKIP LOCKED", []string{"casefiles"}},
		"duplicates collapse": {"SELECT 1 FROM a JOIN a b ON true", []string{"a"}},
		"block comment":       {"/* the open ones */ SELECT 1 /* from evidences */ FROM casefiles", []string{"casefiles"}},
		"quoted quote":        {"SELECT 'it''s from evidences' FROM casefiles", []string{"casefiles"}},
		"open quote":          {"SELECT 1 FROM casefiles WHERE name = 'x", []string{"casefiles"}},
		"in parentheses":      {"(SELECT 1 FROM casefiles) UNION (SELECT 1 FROM evidences)", []string{"casefiles", "evidences"}},
		"sum over nested":     {"SELECT SUM((a + b)) FROM casefiles", []string{"casefiles"}},
		"cte with columns":    {"WITH a(n, m) AS (SELECT 1, 2 FROM t1) SELECT n FROM a", []string{"t1"}},
		"sorted":              {"SELECT 1 FROM zeta JOIN alpha ON true", []string{"alpha", "zeta"}},
	}
	for name, example := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, example.want, dddcheck.TablesNamed(example.sql, nil))
		})
	}
}

func TestTablesNamedIgnoresWhatIsNotATable(t *testing.T) {
	cases := map[string]string{
		"function in from":      "SELECT * FROM generate_series(1, 3)",
		"function with space":   "SELECT * FROM generate_series (1, 3)",
		"unnest":                "SELECT * FROM unnest($1::int[])",
		"information schema":    "SELECT 1 FROM information_schema.tables",
		"pg catalog":            "SELECT 1 FROM pg_catalog.pg_class",
		"pg table":              "SELECT 1 FROM pg_indexes",
		"extract from":          "SELECT EXTRACT(EPOCH FROM created_at) FROM (SELECT now() AS created_at) s",
		"substring from":        "SELECT SUBSTRING(name FROM 2) AS part",
		"trim from":             "SELECT TRIM(BOTH ' ' FROM name) AS part",
		"distinct from":         "SELECT 1 WHERE a IS DISTINCT FROM b",
		"not distinct from":     "SELECT 1 WHERE a IS NOT DISTINCT FROM b",
		"for update":            "SELECT 1 FOR UPDATE",
		"placeholder":           "SELECT 1 FROM %s",
		"positional":            "SELECT 1 FROM $1",
		"concatenation":         "INSERT INTO ",
		"open comment":          "/* SELECT 1 FROM casefiles",
		"comment never closed":  "SELECT 1 /* FROM casefiles",
		"lateral function":      "SELECT 1 FROM LATERAL jsonb_each($1) AS e",
		"prose from":            "could not read from the queue",
		"prose update":          "update the cache before reading",
		"prose delete":          "Delete from the list of items to remove",
		"no statement":          "casefiles",
		"empty":                 "",
		"url":                   "https://example.test/from/casefiles",
		"select without from":   "SELECT 1",
		"update without set":    "UPDATE casefiles",
		"not a keyword prefix":  "SELECT 1 FROMM casefiles",
		"column named from_set": "SELECT from_date FROM_DATE",
	}
	for name, sql := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, dddcheck.TablesNamed(sql, nil))
		})
	}
}

func TestNormaliseTableLowercasesUnquotesAndDropsThePublicSchema(t *testing.T) {
	assert.Equal(t, "casefiles", dddcheck.NormaliseTable(`"Public"."Casefiles"`))
	assert.Equal(t, "audit.events", dddcheck.NormaliseTable("Audit.Events"))
	assert.Equal(t, "casefiles", dddcheck.NormaliseTable("  casefiles "))
}

func TestTablesNamedSkipsNamesDefinedElsewhere(t *testing.T) {
	definition := "WITH latest AS (SELECT id FROM casefiles c)"
	use := "SELECT l.id FROM latest l JOIN rulings r ON r.casefile_id = l.id"

	assert.Equal(t, []string{"latest", "rulings"}, dddcheck.TablesNamed(use, nil))
	assert.Equal(t, []string{"rulings"}, dddcheck.TablesNamed(use, dddcheck.CommonTableExpressions(definition)))
}

func TestCommonTableExpressionsNamesTheQueriesOfAWithClause(t *testing.T) {
	assert.Equal(t, []string{"a", "b"}, dddcheck.CommonTableExpressions("WITH RECURSIVE a(n) AS (SELECT 1), b AS MATERIALIZED (SELECT 2) SELECT * FROM a, b"))
	assert.Empty(t, dddcheck.CommonTableExpressions("SELECT CAST(x AS integer) FROM t"))
	assert.Equal(t, []string{"a"}, dddcheck.CommonTableExpressions("WITH a(n, (m)) AS (SELECT 1) SELECT 1"))
	assert.Empty(t, dddcheck.CommonTableExpressions("SELECT 1 + 2 AS (3)"))
	assert.Empty(t, dddcheck.CommonTableExpressions("the value is x AS (not sql)"))
}
