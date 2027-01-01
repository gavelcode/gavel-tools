package rust_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type finding struct {
	Rule  string
	Level string
	URI   string
	Line  int
}

type submission struct {
	Findings []finding
	Failed   bool
	Notes    []string
}

const (
	testdata     = "examples/rust/testdata/"
	prefix       = "examples_rust_testdata_"
	archtestRule = "rust-domain-not-infra"
)

func submissions(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, path := range strings.Fields(strings.Join(os.Args[1:], " ")) {
		data, err := os.ReadFile(filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"), path))
		require.NoError(t, err)
		files[filepath.Base(path)] = data
	}
	return files
}

func read(t *testing.T, target, tool string) submission {
	t.Helper()
	data, present := submissions(t)[prefix+target+"."+tool+".sarif"]
	require.True(t, present, "no %s submission for %s", tool, target)
	var document struct {
		Runs []struct {
			Results []struct {
				RuleID    string `json:"ruleId"`
				Level     string `json:"level"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI string `json:"uri"`
						} `json:"artifactLocation"`
						Region struct {
							StartLine int `json:"startLine"`
						} `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
			Invocations []struct {
				ExecutionSuccessful bool `json:"executionSuccessful"`
				Notifications       []struct {
					Message struct {
						Text string `json:"text"`
					} `json:"message"`
				} `json:"toolExecutionNotifications"`
			} `json:"invocations"`
		} `json:"runs"`
	}
	require.NoError(t, json.Unmarshal(data, &document))
	run := document.Runs[0]
	result := submission{Findings: []finding{}, Failed: len(run.Invocations) > 0 && !run.Invocations[0].ExecutionSuccessful}
	for _, found := range run.Results {
		location := found.Locations[0].PhysicalLocation
		result.Findings = append(result.Findings, finding{
			Rule:  found.RuleID,
			Level: found.Level,
			URI:   strings.TrimPrefix(location.ArtifactLocation.URI, testdata),
			Line:  location.Region.StartLine,
		})
	}
	for _, note := range run.Invocations[0].Notifications {
		result.Notes = append(result.Notes, note.Message.Text)
	}
	return result
}

func violation(uri string, line int) finding {
	return finding{Rule: archtestRule, Level: "error", URI: uri, Line: line}
}

func TestEveryWayADomainFileReachesInfrastructureIsReported(t *testing.T) {
	want := []finding{violation("app/src/domain.rs", 21)}
	lines := map[string]int{
		"a01_control_use":             1,
		"a02_path_in_body":            1,
		"a03_path_in_type":            1,
		"a04_super_from_file_module":  1,
		"a05_use_inside_one_line_fn":  1,
		"a06_use_after_attribute":     1,
		"a07_after_slash_star_string": 2,
		"a08_super_in_inline_module":  2,
		"a09_dollar_crate":            1,
		"a10_alias_of_root":           2,
		"a11_glob_of_root":            2,
		"a12_glob_of_super":           2,
		"a13_qualified":               1,
		"a14_path_attribute":          2,
		"a15_control_multiline":       1,
		"a17_split_path":              1,
	}
	names := make([]string, 0, len(lines))
	for name := range lines {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		want = append(want, violation("app/src/domain/"+name+".rs", lines[name]))
	}
	assert.Equal(t, want, read(t, "app_app", "archtest").Findings)
}

func TestDomainFilesThatOnlyLookLikeInfrastructureAreNotReported(t *testing.T) {
	for _, finding := range read(t, "app_app", "archtest").Findings {
		assert.NotContains(t, finding.URI, "/n0")
	}
}

func TestACrateReachesAnotherThroughEveryKindOfName(t *testing.T) {
	for target, file := range map[string]string{
		"dom_b1_control":         "b1",
		"dom_b2_alias":           "b2",
		"dom_b3_path_only":       "b3",
		"dom_b4_extern_crate":    "b4",
		"dom_b5_no_src_dir":      "b5",
		"dom_b6_alias_target":    "b6",
		"dom_b7_binary":          "b7",
		"dom_b9_group":           "b9",
		"dom_b12_alias_in_group": "b12",
	} {
		assert.Equal(t, []finding{violation("dom/src/"+file+".rs", 1)}, read(t, target, "archtest").Findings, target)
	}
}

func TestACrateThatOnlyUsesAnAllowedCrateIsNotReported(t *testing.T) {
	assert.Empty(t, read(t, "dom_b8_allowed", "archtest").Findings)
}

func TestTheBuildScriptOfACrateIsCheckedThroughTheCrate(t *testing.T) {
	assert.Equal(t, []finding{violation("dom/build.rs", 4)}, read(t, "dom_b11_build_", "archtest").Findings)
	assert.Equal(t, []finding{{Rule: "clippy::len_zero", Level: "warning", URI: "dom/build.rs", Line: 3}}, read(t, "dom_b11_build_", "clippy").Findings)
}

func TestTheProcMacroOfACrateIsCheckedAsATargetOfItsOwn(t *testing.T) {
	assert.Empty(t, read(t, "dom_b10_proc_macro", "clippy").Findings)
	assert.Equal(t, []finding{{Rule: "clippy::needless_return", Level: "warning", URI: "infra/macros/src/lib.rs", Line: 5}}, read(t, "infra_macros_thing_macros", "clippy").Findings)
}

func TestLintsClippyDeniesByDefaultAreErrors(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "clippy::needless_return", Level: "error", URI: "clip/src/k2_levels.rs", Line: 2},
		{Rule: "clippy::approx_constant", Level: "error", URI: "clip/src/k2_levels.rs", Line: 3},
		{Rule: "clippy::eq_op", Level: "error", URI: "clip/src/k2_levels.rs", Line: 4},
	}, read(t, "clip_k2_levels", "clippy").Findings)
}

func TestLintsDeniedByAFlagAreErrors(t *testing.T) {
	for _, target := range []string{"clip_k3_flag_deny", "clip_k4_flag_forbid", "clip_k5_flag_group"} {
		assert.Equal(t, []finding{{Rule: "clippy::needless_return", Level: "error", URI: "clip/src/" + strings.TrimPrefix(target, "clip_") + ".rs", Line: 2}}, read(t, target, "clippy").Findings, target)
	}
}

func TestLintsNobodyRaisedStayWarnings(t *testing.T) {
	assert.Equal(t, []finding{
		{Rule: "clippy::unnecessary_unwrap", Level: "warning", URI: "clip/src/k1.rs", Line: 1},
		{Rule: "clippy::needless_return", Level: "warning", URI: "clip/src/k1.rs", Line: 1},
	}, read(t, "clip_k1", "clippy").Findings)
}

func TestEveryKindOfRustTargetIsChecked(t *testing.T) {
	for target, want := range map[string]finding{
		"clip_k6_binary": {Rule: "clippy::len_zero", Level: "warning", URI: "clip/src/k6_binary.rs", Line: 1},
		"clip_k7_macro":  {Rule: "clippy::needless_return", Level: "warning", URI: "clip/src/k7_macro.rs", Line: 3},
		"clip_k8_shared": {Rule: "clippy::needless_return", Level: "warning", URI: "clip/src/k8_shared.rs", Line: 2},
		"clip_k9_static": {Rule: "clippy::needless_return", Level: "warning", URI: "clip/src/k9_static.rs", Line: 2},
		"clip_it":        {Rule: "clippy::len_zero", Level: "warning", URI: "clip/tests/it.rs", Line: 2},
		"clip_k1_test":   {Rule: "clippy::len_zero", Level: "warning", URI: "clip/src/k1.rs", Line: 5},
	} {
		assert.Contains(t, read(t, target, "clippy").Findings, want, target)
	}
}

func TestATargetTaggedToSkipClippyFailsAndSaysHowToFixIt(t *testing.T) {
	result := read(t, "tagged_skipped", "clippy")
	assert.True(t, result.Failed)
	require.Len(t, result.Notes, 1)
	assert.Contains(t, result.Notes[0], "`no-clippy`")
	assert.Contains(t, result.Notes[0], "tells the Rust rules to skip Clippy")
	assert.Contains(t, result.Notes[0], "Remove the tag")
}

func TestTheLevelOfAnAttributeSpreadOverSeveralLinesIsKept(t *testing.T) {
	want := []finding{
		{Rule: "clippy::needless_return", Level: "error", URI: "clip/src/k10_multiline.rs", Line: 7},
		{Rule: "clippy::len_zero", Level: "error", URI: "clip/src/k10_multiline.rs", Line: 15},
	}
	assert.Equal(t, want[:1], read(t, "clip_k10_multiline", "clippy").Findings)
	assert.Equal(t, want, read(t, "clip_k10_multiline_test", "clippy").Findings)
}
