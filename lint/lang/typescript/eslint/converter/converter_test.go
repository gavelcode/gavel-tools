package converter_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/lang/typescript/eslint/converter"
)

func decode(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var out map[string]any
	require.NoError(t, json.Unmarshal(b, &out))
	return out
}

func TestConvert_EmptyResultsProducesValidSARIF(t *testing.T) {
	out, err := converter.Convert([]byte(`[]`))

	require.NoError(t, err)
	d := decode(t, out)
	assert.Equal(t, "2.1.0", d["version"])
	runs := d["runs"].([]any)
	require.Len(t, runs, 1)
	run := runs[0].(map[string]any)
	driver := run["tool"].(map[string]any)["driver"].(map[string]any)
	assert.Equal(t, "eslint", driver["name"])
	assert.Empty(t, run["results"])
}

func TestConvert_MapsErrorSeverityAndLocation(t *testing.T) {
	in := `[{"filePath":"/ws/src/App.tsx","messages":[
		{"ruleId":"react-hooks/rules-of-hooks","severity":2,"message":"bad hook","line":10,"column":5,"endLine":10,"endColumn":20}
	]}]`

	out, err := converter.Convert([]byte(in))

	require.NoError(t, err)
	res := decode(t, out)["runs"].([]any)[0].(map[string]any)["results"].([]any)
	require.Len(t, res, 1)
	r := res[0].(map[string]any)
	assert.Equal(t, "react-hooks/rules-of-hooks", r["ruleId"])
	assert.Equal(t, "error", r["level"])
	assert.Equal(t, "bad hook", r["message"].(map[string]any)["text"])
	region := r["locations"].([]any)[0].(map[string]any)["physicalLocation"].(map[string]any)["region"].(map[string]any)
	assert.EqualValues(t, 10, region["startLine"])
	assert.EqualValues(t, 5, region["startColumn"])
	assert.EqualValues(t, 20, region["endColumn"])
}

func TestConvert_Severity1IsWarning(t *testing.T) {
	in := `[{"filePath":"a.ts","messages":[{"ruleId":"no-unused-vars","severity":1,"message":"m","line":1,"column":1}]}]`

	out, err := converter.Convert([]byte(in))

	require.NoError(t, err)
	r := decode(t, out)["runs"].([]any)[0].(map[string]any)["results"].([]any)[0].(map[string]any)
	assert.Equal(t, "warning", r["level"])
}

func TestConvert_DeclaresEachRuleOnce(t *testing.T) {
	in := `[{"filePath":"a.ts","messages":[
		{"ruleId":"r1","severity":2,"message":"m","line":1,"column":1},
		{"ruleId":"r1","severity":2,"message":"m2","line":2,"column":1}
	]}]`

	out, err := converter.Convert([]byte(in))

	require.NoError(t, err)
	rules := decode(t, out)["runs"].([]any)[0].(map[string]any)["tool"].(map[string]any)["driver"].(map[string]any)["rules"].([]any)
	assert.Len(t, rules, 1, "duplicate rule ids collapse to one rule declaration")
}

func TestConvert_NullRuleIDFallsBackToEslint(t *testing.T) {
	in := `[{"filePath":"a.ts","messages":[{"ruleId":null,"severity":2,"message":"Parsing error","line":1,"column":1}]}]`

	out, err := converter.Convert([]byte(in))

	require.NoError(t, err)
	r := decode(t, out)["runs"].([]any)[0].(map[string]any)["results"].([]any)[0].(map[string]any)
	assert.Equal(t, "eslint", r["ruleId"], "syntax errors with no rule id are attributed to eslint itself")
}

func TestConvert_FilesWithNoMessagesYieldNoResults(t *testing.T) {
	in := `[{"filePath":"clean.ts","messages":[]}]`

	out, err := converter.Convert([]byte(in))

	require.NoError(t, err)
	assert.Empty(t, decode(t, out)["runs"].([]any)[0].(map[string]any)["results"])
}

func TestConvert_InvalidJSONErrors(t *testing.T) {
	_, err := converter.Convert([]byte(`not json`))

	require.Error(t, err)
}

const realEslintOutput = `[{"filePath":"/ws/svc/bad.js","messages":[{"ruleId":null,"fatal":true,"severity":2,"message":"Parsing error: Unexpected token ;","line":1,"column":9}],"suppressedMessages":[],"errorCount":1,"fatalErrorCount":1,"warningCount":0,"fixableErrorCount":0,"fixableWarningCount":0,"source":"var x = ;\n","usedDeprecatedRules":[]},{"filePath":"/ws/svc/bad2.js","messages":[{"ruleId":null,"fatal":true,"severity":2,"message":"Parsing error: Unexpected token (","line":1,"column":10}],"suppressedMessages":[],"errorCount":1,"fatalErrorCount":1,"warningCount":0,"fixableErrorCount":0,"fixableWarningCount":0,"source":"function ( {\n","usedDeprecatedRules":[]},{"filePath":"/ws/svc/ok.js","messages":[{"ruleId":"no-unused-vars","severity":1,"message":"'y' is assigned a value but never used.","line":1,"column":5,"messageId":"unusedVar","endLine":1,"endColumn":6}],"suppressedMessages":[],"errorCount":0,"fatalErrorCount":0,"warningCount":1,"fixableErrorCount":0,"fixableWarningCount":0,"source":"var y = 1;\n","usedDeprecatedRules":[]}]`

func invocation(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	invocations, ok := doc["runs"].([]any)[0].(map[string]any)["invocations"].([]any)
	require.True(t, ok, "the run must say whether the analysis completed")
	require.Len(t, invocations, 1)
	return invocations[0].(map[string]any)
}

func notes(inv map[string]any) []string {
	var texts []string
	list, _ := inv["toolExecutionNotifications"].([]any)
	for _, entry := range list {
		note := entry.(map[string]any)
		texts = append(texts, note["level"].(string)+": "+note["message"].(map[string]any)["text"].(string))
	}
	return texts
}

func TestConvert_FilesThatCannotBeParsedMakeTheRunIncomplete(t *testing.T) {
	out, err := converter.Convert([]byte(realEslintOutput))

	require.NoError(t, err)
	doc := decode(t, out)
	inv := invocation(t, doc)
	assert.Equal(t, true, inv["executionSuccessful"])
	texts := notes(inv)
	require.Len(t, texts, 1)
	assert.Contains(t, texts[0], "warning: ")
	assert.Contains(t, texts[0], "2 file(s)")
	assert.Contains(t, texts[0], "incomplete")
	assert.Contains(t, texts[0], "/ws/svc/bad.js:1")
	assert.Contains(t, texts[0], "Unexpected token ;")
}

func TestConvert_TheParseErrorStaysAsAFinding(t *testing.T) {
	out, err := converter.Convert([]byte(realEslintOutput))

	require.NoError(t, err)
	results := decode(t, out)["runs"].([]any)[0].(map[string]any)["results"].([]any)
	require.Len(t, results, 3)
	first := results[0].(map[string]any)
	assert.Equal(t, "eslint", first["ruleId"])
	assert.Equal(t, "error", first["level"])
}

func TestConvert_ACleanRunSaysItCompleted(t *testing.T) {
	out, err := converter.Convert([]byte(`[{"filePath":"clean.ts","messages":[]}]`))

	require.NoError(t, err)
	inv := invocation(t, decode(t, out))
	assert.Equal(t, true, inv["executionSuccessful"])
	assert.Empty(t, notes(inv))
}

func TestConvert_ARuleErrorWithoutFatalIsNotAParseFailure(t *testing.T) {
	in := `[{"filePath":"a.ts","messages":[{"ruleId":"no-undef","severity":2,"message":"x is not defined","line":1,"column":1}]}]`

	out, err := converter.Convert([]byte(in))

	require.NoError(t, err)
	assert.Empty(t, notes(invocation(t, decode(t, out))))
}

func TestConvert_TheNoteNamesTheWorkspacePathNotTheSandboxOne(t *testing.T) {
	in := `[{"filePath":"/p/sandbox/12/execroot/_main/web/a.ts","messages":[{"ruleId":null,"fatal":true,"severity":2,"message":"Parsing error: x","line":3,"column":1}]}]`

	out, err := converter.Convert([]byte(in))

	require.NoError(t, err)
	texts := notes(invocation(t, decode(t, out)))
	require.Len(t, texts, 1)
	assert.Contains(t, texts[0], "First: web/a.ts:3: Parsing error: x")
	assert.NotContains(t, texts[0], "execroot")
}

func TestConvert_TheLocationIsTheWorkspacePathNotTheCopyInTheSandbox(t *testing.T) {
	in := `[{"filePath":"/p/sandbox/12/execroot/_main/bazel-out/darwin_arm64-fastbuild/bin/web/a.ts","messages":[{"ruleId":"no-undef","severity":2,"message":"x","line":2,"column":1}]}]`

	out, err := converter.Convert([]byte(in))

	require.NoError(t, err)
	assert.Contains(t, string(out), `"uri": "web/a.ts"`)
}
