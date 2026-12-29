package converter_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/clippy/converter"
)

const sampleDiagnostics = `{"$message_type":"artifact","artifact":"out/backend.d","emit":"dep-info"}
{"$message_type":"diagnostic","message":"unneeded return statement","code":{"code":"clippy::needless_return","explanation":null},"level":"warning","spans":[{"file_name":"backend/src/domain/order.rs","byte_start":1280,"byte_end":1290,"line_start":53,"line_end":53,"column_start":9,"column_end":19,"is_primary":true,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null}],"children":[],"rendered":"..."}
{"$message_type":"diagnostic","message":"writing &String instead of &str","code":{"code":"clippy::ptr_arg","explanation":null},"level":"error","spans":[{"file_name":"backend/src/domain/customer.rs","byte_start":565,"byte_end":572,"line_start":27,"line_end":27,"column_start":47,"column_end":54,"is_primary":true,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null}],"children":[],"rendered":"..."}
{"$message_type":"diagnostic","message":"some lint without code","code":null,"level":"warning","spans":[{"file_name":"backend/src/lib.rs","byte_start":0,"byte_end":10,"line_start":1,"line_end":1,"column_start":1,"column_end":11,"is_primary":true,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null}],"children":[],"rendered":"..."}
`

func TestConvertProducesValidSARIF(t *testing.T) {
	sarif, err := converter.Convert([]byte(sampleDiagnostics), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	assert.Equal(t, "2.1.0", doc["version"])
	runs := doc["runs"].([]any)
	require.Len(t, runs, 1)
}

func TestConvertExtractsDiagnosticsOnly(t *testing.T) {
	sarif, err := converter.Convert([]byte(sampleDiagnostics), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)
	assert.Len(t, results, 2, "must skip artifacts and diagnostics without code")
}

func TestConvertMapsRuleIDFromCode(t *testing.T) {
	sarif, err := converter.Convert([]byte(sampleDiagnostics), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)

	first := results[0].(map[string]any)
	assert.Equal(t, "clippy::needless_return", first["ruleId"])

	second := results[1].(map[string]any)
	assert.Equal(t, "clippy::ptr_arg", second["ruleId"])
}

func TestConvertMapsSeverity(t *testing.T) {
	sarif, err := converter.Convert([]byte(sampleDiagnostics), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)

	assert.Equal(t, "warning", results[0].(map[string]any)["level"])
	assert.Equal(t, "error", results[1].(map[string]any)["level"])
}

func TestConvertMapsLocation(t *testing.T) {
	sarif, err := converter.Convert([]byte(sampleDiagnostics), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)
	loc := results[0].(map[string]any)["locations"].([]any)[0].(map[string]any)
	phys := loc["physicalLocation"].(map[string]any)

	assert.Equal(t, "backend/src/domain/order.rs", phys["artifactLocation"].(map[string]any)["uri"])
	region := phys["region"].(map[string]any)
	assert.Equal(t, float64(53), region["startLine"])
	assert.Equal(t, float64(9), region["startColumn"])
}

func TestConvertEmptyInput(t *testing.T) {
	sarif, err := converter.Convert([]byte(""), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)
	assert.Empty(t, results)
}

func TestConvertSkipsNonPrimarySpans(t *testing.T) {
	input := `{"$message_type":"diagnostic","message":"test","code":{"code":"test::rule","explanation":null},"level":"warning","spans":[{"file_name":"a.rs","byte_start":0,"byte_end":1,"line_start":1,"line_end":1,"column_start":1,"column_end":2,"is_primary":false,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null},{"file_name":"b.rs","byte_start":0,"byte_end":1,"line_start":5,"line_end":5,"column_start":3,"column_end":4,"is_primary":true,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null}],"children":[],"rendered":"..."}`

	sarif, err := converter.Convert([]byte(input), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)
	require.Len(t, results, 1)

	loc := results[0].(map[string]any)["locations"].([]any)[0].(map[string]any)
	phys := loc["physicalLocation"].(map[string]any)
	assert.Equal(t, "b.rs", phys["artifactLocation"].(map[string]any)["uri"], "must use primary span")
	assert.Equal(t, float64(5), phys["region"].(map[string]any)["startLine"])
}

func TestConvertSkipsBlankLines(t *testing.T) {
	input := "\n\n" + `{"$message_type":"diagnostic","message":"test","code":{"code":"test::rule","explanation":null},"level":"warning","spans":[{"file_name":"a.rs","byte_start":0,"byte_end":1,"line_start":1,"line_end":1,"column_start":1,"column_end":2,"is_primary":true,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null}],"children":[],"rendered":"..."}` + "\n\n"

	sarif, err := converter.Convert([]byte(input), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)
	assert.Len(t, results, 1)
}

func TestConvertSkipsInvalidJSON(t *testing.T) {
	input := "not json at all\n" + `{"$message_type":"diagnostic","message":"test","code":{"code":"test::rule","explanation":null},"level":"warning","spans":[{"file_name":"a.rs","byte_start":0,"byte_end":1,"line_start":1,"line_end":1,"column_start":1,"column_end":2,"is_primary":true,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null}],"children":[],"rendered":"..."}`

	sarif, err := converter.Convert([]byte(input), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)
	assert.Len(t, results, 1)
}

func TestConvertSkipsNoteLevelDiagnostics(t *testing.T) {
	input := `{"$message_type":"diagnostic","message":"note msg","code":{"code":"test::note","explanation":null},"level":"note","spans":[{"file_name":"a.rs","byte_start":0,"byte_end":1,"line_start":1,"line_end":1,"column_start":1,"column_end":2,"is_primary":true,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null}],"children":[],"rendered":"..."}`

	sarif, err := converter.Convert([]byte(input), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)
	assert.Empty(t, results)
}

func TestConvertSkipsEmptySpans(t *testing.T) {
	input := `{"$message_type":"diagnostic","message":"no spans","code":{"code":"test::empty","explanation":null},"level":"warning","spans":[],"children":[],"rendered":"..."}`

	sarif, err := converter.Convert([]byte(input), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)
	assert.Empty(t, results)
}

func TestConvertFallsBackToFirstSpan(t *testing.T) {
	input := `{"$message_type":"diagnostic","message":"no primary","code":{"code":"test::fallback","explanation":null},"level":"warning","spans":[{"file_name":"first.rs","byte_start":0,"byte_end":1,"line_start":10,"line_end":10,"column_start":5,"column_end":6,"is_primary":false,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null},{"file_name":"second.rs","byte_start":0,"byte_end":1,"line_start":20,"line_end":20,"column_start":1,"column_end":2,"is_primary":false,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null}],"children":[],"rendered":"..."}`

	sarif, err := converter.Convert([]byte(input), "")
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	results := doc["runs"].([]any)[0].(map[string]any)["results"].([]any)
	require.Len(t, results, 1)

	loc := results[0].(map[string]any)["locations"].([]any)[0].(map[string]any)
	phys := loc["physicalLocation"].(map[string]any)
	assert.Equal(t, "first.rs", phys["artifactLocation"].(map[string]any)["uri"])
	assert.Equal(t, float64(10), phys["region"].(map[string]any)["startLine"])
}

const realCompileError = `{"$message_type":"diagnostic","message":"expected expression, found ` + "`;`" + `","code":null,"level":"error","spans":[{"file_name":"backend/src/lib.rs","byte_start":19,"byte_end":20,"line_start":3,"line_end":3,"column_start":19,"column_end":20,"is_primary":true,"text":[],"label":"expected expression","suggested_replacement":null,"suggestion_applicability":null,"expansion":null}],"children":[],"rendered":"..."}
{"$message_type":"diagnostic","message":"aborting due to 1 previous error","code":null,"level":"error","spans":[],"children":[],"rendered":"error: aborting due to 1 previous error\n\n"}
`

const realCodedCompileError = `{"$message_type":"diagnostic","message":"cannot find value ` + "`undefined_thing`" + ` in this scope","code":{"code":"E0425","explanation":"An unresolved name was used."},"level":"error","spans":[{"file_name":"backend/src/lib.rs","byte_start":19,"byte_end":20,"line_start":2,"line_end":2,"column_start":19,"column_end":20,"is_primary":true,"text":[],"label":null,"suggested_replacement":null,"suggestion_applicability":null,"expansion":null}],"children":[],"rendered":"..."}
`

func runOf(t *testing.T, sarif []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	require.NoError(t, json.Unmarshal(sarif, &doc))
	return doc["runs"].([]any)[0].(map[string]any)
}

func invocationOf(t *testing.T, run map[string]any) map[string]any {
	t.Helper()
	invocations, ok := run["invocations"].([]any)
	require.True(t, ok, "the run must say whether the analysis completed")
	require.Len(t, invocations, 1)
	return invocations[0].(map[string]any)
}

func noteTexts(invocation map[string]any) []string {
	var texts []string
	notes, _ := invocation["toolExecutionNotifications"].([]any)
	for _, note := range notes {
		entry := note.(map[string]any)
		texts = append(texts, entry["level"].(string)+": "+entry["message"].(map[string]any)["text"].(string))
	}
	return texts
}

func TestConvertKeepsEveryDiagnosticAfterAVeryLongLine(t *testing.T) {
	long := `{"$message_type":"diagnostic","message":"` + strings.Repeat("x", 200*1024) + `","code":{"code":"clippy::long","explanation":null},"level":"warning","spans":[{"file_name":"a.rs","line_start":1,"line_end":1,"column_start":1,"column_end":2,"is_primary":true}],"children":[],"rendered":""}`
	after := `{"$message_type":"diagnostic","message":"later","code":{"code":"clippy::later","explanation":null},"level":"warning","spans":[{"file_name":"b.rs","line_start":7,"line_end":7,"column_start":1,"column_end":2,"is_primary":true}],"children":[],"rendered":""}`

	sarif, err := converter.Convert([]byte(long+"\n"+after+"\n"), "")
	require.NoError(t, err)

	run := runOf(t, sarif)
	results := run["results"].([]any)
	require.Len(t, results, 2)
	assert.Equal(t, "clippy::later", results[1].(map[string]any)["ruleId"])
	assert.Empty(t, noteTexts(invocationOf(t, run)))
}

func TestConvertACleanRunSaysItCompleted(t *testing.T) {
	sarif, err := converter.Convert([]byte(sampleDiagnostics), "")
	require.NoError(t, err)

	invocation := invocationOf(t, runOf(t, sarif))

	assert.Equal(t, true, invocation["executionSuccessful"])
	assert.Empty(t, noteTexts(invocation))
}

func TestConvertAJSONLineThatCannotBeReadMakesTheRunIncomplete(t *testing.T) {
	input := `{"$message_type":"diagnostic","message":"cut off","code":{"code":"clippy::x"` + "\n"

	sarif, err := converter.Convert([]byte(input), "")
	require.NoError(t, err)

	invocation := invocationOf(t, runOf(t, sarif))
	assert.Equal(t, true, invocation["executionSuccessful"])
	notes := noteTexts(invocation)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "warning: ")
	assert.Contains(t, notes[0], "line 1")
	assert.Contains(t, notes[0], "incomplete")
}

func TestConvertPlainTextLinesAreNotUnreadableJSON(t *testing.T) {
	sarif, err := converter.Convert([]byte("   Checking cr v0.1.0\n"), "")
	require.NoError(t, err)

	assert.Empty(t, noteTexts(invocationOf(t, runOf(t, sarif))))
}

func TestConvertACompilerErrorWithoutCodeMakesTheRunIncomplete(t *testing.T) {
	sarif, err := converter.Convert([]byte(realCompileError), "")
	require.NoError(t, err)

	run := runOf(t, sarif)
	invocation := invocationOf(t, run)
	assert.Equal(t, true, invocation["executionSuccessful"])
	notes := noteTexts(invocation)
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "warning: ")
	assert.Contains(t, notes[0], "expected expression, found `;`")
	assert.Contains(t, notes[0], "backend/src/lib.rs:3")
	assert.NotContains(t, notes[0], "aborting")
	assert.Empty(t, run["results"])
}

func TestConvertACompilerErrorWithACodeMakesTheRunIncompleteAndKeepsItsFinding(t *testing.T) {
	sarif, err := converter.Convert([]byte(realCodedCompileError), "")
	require.NoError(t, err)

	run := runOf(t, sarif)
	notes := noteTexts(invocationOf(t, run))
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "cannot find value")
	assert.Len(t, run["results"], 1)
}

func TestConvertAnErrorLevelLintIsNotACompilerError(t *testing.T) {
	sarif, err := converter.Convert([]byte(sampleDiagnostics), "")
	require.NoError(t, err)

	assert.Empty(t, noteTexts(invocationOf(t, runOf(t, sarif))))
}

const wholeCrateLint = `{"$message_type":"diagnostic","message":"multiple versions for dependency ` + "`syn`" + `: 1.0.109, 2.0.1","code":{"code":"clippy::multiple_crate_versions","explanation":null},"level":"warning","spans":[],"children":[],"rendered":"..."}
`

func TestConvertAWholeCrateLintGoesOnTheRootFile(t *testing.T) {
	sarif, err := converter.Convert([]byte(wholeCrateLint), "backend/src/lib.rs")
	require.NoError(t, err)

	results := runOf(t, sarif)["results"].([]any)
	require.Len(t, results, 1)
	result := results[0].(map[string]any)
	assert.Equal(t, "clippy::multiple_crate_versions", result["ruleId"])
	physical := result["locations"].([]any)[0].(map[string]any)["physicalLocation"].(map[string]any)
	assert.Equal(t, "backend/src/lib.rs", physical["artifactLocation"].(map[string]any)["uri"])
	assert.Equal(t, float64(1), physical["region"].(map[string]any)["startLine"])
}

func TestConvertAWholeCrateLintWithoutARootIsNotInvented(t *testing.T) {
	sarif, err := converter.Convert([]byte(wholeCrateLint), "")
	require.NoError(t, err)

	assert.Empty(t, runOf(t, sarif)["results"])
}

func TestConvertACompilerErrorWithoutASpanStillNamesItsMessage(t *testing.T) {
	input := `{"$message_type":"diagnostic","message":"linking with cc failed","code":null,"level":"error","spans":[],"children":[],"rendered":""}`

	sarif, err := converter.Convert([]byte(input), "")
	require.NoError(t, err)

	notes := noteTexts(invocationOf(t, runOf(t, sarif)))
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "First: linking with cc failed")
}

func TestConvertTheNoteNamesTheWorkspacePathNotTheSandboxOne(t *testing.T) {
	input := `{"$message_type":"diagnostic","message":"expected expression","code":null,"level":"error","spans":[{"file_name":"/p/sandbox/12/execroot/_main/backend/src/lib.rs","line_start":3,"line_end":3,"column_start":1,"column_end":2,"is_primary":true}],"children":[],"rendered":""}`

	sarif, err := converter.Convert([]byte(input), "")
	require.NoError(t, err)

	notes := noteTexts(invocationOf(t, runOf(t, sarif)))
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "First: expected expression (backend/src/lib.rs:3)")
	assert.NotContains(t, notes[0], "execroot")
}
