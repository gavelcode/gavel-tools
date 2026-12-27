package archtest_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/archtest"
)

func TestEvaluate(t *testing.T) {
	layers := map[string][]string{
		"domain":         {"internal/domain/..."},
		"application":    {"internal/application/..."},
		"infrastructure": {"internal/infrastructure/..."},
		"userinterface":  {"internal/userinterface/..."},
	}

	rules := []archtest.Rule{
		{
			Name:   "domain-imports-nothing",
			Source: "domain",
			Deny:   []string{"application", "infrastructure", "userinterface"},
		},
		{
			Name:   "application-no-infra",
			Source: "application",
			Deny:   []string{"infrastructure", "userinterface"},
		},
	}

	tests := []struct {
		name            string
		sourceFile      string
		sourceLayer     string
		imports         []archtest.Import
		wantViolations  int
		wantRuleName    string
		wantTargetLayer string
	}{
		{
			name:        "deniedImportCreatesViolation",
			sourceFile:  "internal/domain/order.go",
			sourceLayer: "domain",
			imports: []archtest.Import{
				{Path: "internal/application/handler.go", Line: 5},
			},
			wantViolations:  1,
			wantRuleName:    "domain-imports-nothing",
			wantTargetLayer: "application",
		},
		{
			name:        "allowedImportCreatesNoViolation",
			sourceFile:  "internal/application/handler.go",
			sourceLayer: "application",
			imports: []archtest.Import{
				{Path: "internal/domain/order.go", Line: 3},
			},
			wantViolations: 0,
		},
		{
			name:        "importOutsideAllLayersIsSkipped",
			sourceFile:  "internal/domain/order.go",
			sourceLayer: "domain",
			imports: []archtest.Import{
				{Path: "fmt", Line: 3},
				{Path: "github.com/external/lib", Line: 4},
			},
			wantViolations: 0,
		},
		{
			name:        "selfLayerImportCreatesNoViolation",
			sourceFile:  "internal/domain/order.go",
			sourceLayer: "domain",
			imports: []archtest.Import{
				{Path: "internal/domain/value.go", Line: 5},
			},
			wantViolations: 0,
		},
		{
			name:        "multipleViolationsFromMultipleImports",
			sourceFile:  "internal/domain/order.go",
			sourceLayer: "domain",
			imports: []archtest.Import{
				{Path: "internal/application/handler.go", Line: 5},
				{Path: "internal/infrastructure/repo.go", Line: 6},
				{Path: "internal/userinterface/http.go", Line: 7},
			},
			wantViolations: 3,
		},
		{
			name:        "noRulesForSourceLayerProducesNoViolations",
			sourceFile:  "internal/userinterface/handler.go",
			sourceLayer: "userinterface",
			imports: []archtest.Import{
				{Path: "internal/domain/order.go", Line: 3},
			},
			wantViolations: 0,
		},
		{
			name:           "emptyImportsProducesNoViolations",
			sourceFile:     "internal/domain/order.go",
			sourceLayer:    "domain",
			imports:        []archtest.Import{},
			wantViolations: 0,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			violations, err := archtest.Evaluate(testCase.sourceFile, testCase.sourceLayer, testCase.imports, layers, rules)

			require.NoError(t, err)
			require.Len(t, violations, testCase.wantViolations)

			if testCase.wantViolations > 0 && testCase.wantRuleName != "" {
				assert.Equal(t, testCase.wantRuleName, violations[0].RuleName)
			}
			if testCase.wantViolations > 0 && testCase.wantTargetLayer != "" {
				assert.Equal(t, testCase.wantTargetLayer, violations[0].TargetLayer)
			}
		})
	}
}

func TestEvaluateStripsModulePrefix(t *testing.T) {
	layers := map[string][]string{
		"domain":        {"core/domain/..."},
		"userinterface": {"core/userinterface/..."},
	}
	rules := []archtest.Rule{
		{Name: "ui-no-domain", Source: "userinterface", Deny: []string{"domain"}},
	}
	imports := []archtest.Import{
		{Path: "github.com/usegavel/gavel/core/domain/project/model", Line: 5},
	}

	analysis, err := archtest.Analyze(
		"core/userinterface/api/v1/server/casefile/handler.go",
		"userinterface",
		imports,
		archtest.Config{Layers: layers, Rules: rules},
		"github.com/usegavel/gavel",
	)
	violations := analysis.Violations

	require.NoError(t, err)

	require.Len(t, violations, 1)
	assert.Equal(t, "ui-no-domain", violations[0].RuleName)
	assert.Equal(t, "domain", violations[0].TargetLayer)
	assert.Equal(t, "core/domain/project/model", violations[0].TargetPkg)
}

func TestAnalyzeIgnoresExternalImports(t *testing.T) {
	layers := map[string][]string{
		"domain": {"core/domain/..."},
	}
	rules := []archtest.Rule{
		{Name: "domain-nothing", Source: "domain", Deny: []string{}},
	}
	imports := []archtest.Import{
		{Path: "github.com/google/uuid", Line: 3},
		{Path: "fmt", Line: 1},
	}

	analysis, err := archtest.Analyze(
		"core/domain/model.go",
		"domain",
		imports,
		archtest.Config{Layers: layers, Rules: rules},
		"github.com/usegavel/gavel",
	)

	require.NoError(t, err)

	assert.Empty(t, analysis.Violations)
}

func TestEvaluateViolationFields(t *testing.T) {
	layers := map[string][]string{
		"domain":      {"internal/domain/..."},
		"application": {"internal/application/..."},
	}

	rules := []archtest.Rule{
		{Name: "no-app", Source: "domain", Deny: []string{"application"}},
	}

	imports := []archtest.Import{
		{Path: "internal/application/service.go", Line: 10},
	}

	violations, err := archtest.Evaluate("internal/domain/model.go", "domain", imports, layers, rules)

	require.NoError(t, err)
	require.Len(t, violations, 1)
	violation := violations[0]
	assert.Equal(t, "no-app", violation.RuleName)
	assert.Equal(t, "internal/domain/model.go", violation.SourceFile)
	assert.Equal(t, 10, violation.SourceLine)
	assert.Equal(t, "internal/domain", violation.SourcePkg)
	assert.Equal(t, "domain", violation.SourceLayer)
	assert.Equal(t, "internal/application/service.go", violation.TargetPkg)
	assert.Equal(t, "application", violation.TargetLayer)
	assert.Contains(t, violation.Message, "denied")
}

func TestEvaluateFailsOnAnImportClaimedEquallyByTwoLayers(t *testing.T) {
	layers := map[string][]string{
		"contexts":       {"core/casefile/..."},
		"domain":         {"core/**/domain/..."},
		"infrastructure": {"core/**/infrastructure/..."},
	}
	rules := []archtest.Rule{{Name: "domain-imports-nothing", Source: "infrastructure", Deny: []string{"domain"}}}
	imports := []archtest.Import{{Path: "core/casefile/domain/aggregates", Line: 7}}

	violations, err := archtest.Evaluate("core/iam/infrastructure/x.go", "infrastructure", imports, layers, rules)

	require.ErrorIs(t, err, archtest.ErrAmbiguousLayer)
	assert.Contains(t, err.Error(), "core/casefile/domain/aggregates")
	assert.Empty(t, violations)
}

func TestAnalyzeFailsOnAnAmbiguousImportToo(t *testing.T) {
	layers := map[string][]string{
		"contexts":       {"core/casefile/..."},
		"domain":         {"core/**/domain/..."},
		"infrastructure": {"core/**/infrastructure/..."},
	}
	rules := []archtest.Rule{{Name: "domain-imports-nothing", Source: "infrastructure", Deny: []string{"domain"}}}
	imports := []archtest.Import{{Path: "example.test/app/core/casefile/domain/aggregates", Line: 7}}

	_, err := archtest.Analyze("core/iam/infrastructure/x.go", "infrastructure", imports, archtest.Config{Layers: layers, Rules: rules}, "example.test/app")

	require.ErrorIs(t, err, archtest.ErrAmbiguousLayer)
}

func TestEvaluateIgnoresAnAmbiguousImportWhenNoRuleCanTouchIt(t *testing.T) {
	layers := map[string][]string{"alpha": {"com/acme/..."}, "beta": {"com/acme/..."}, "free": {"free/..."}}
	rules := []archtest.Rule{{Name: "r", Source: "free", Deny: []string{"free"}}}
	imports := []archtest.Import{{Path: "com/acme/x", Line: 1}}

	violations, err := archtest.Evaluate("free/x.go", "free", imports, layers, rules)

	require.NoError(t, err)
	assert.Empty(t, violations)
}

func TestEvaluateReportsThePackageOfAGeneratedSource(t *testing.T) {
	layers := map[string][]string{
		"domain":      {"internal/domain/..."},
		"application": {"internal/application/..."},
	}
	rules := []archtest.Rule{{Name: "no-app", Source: "domain", Deny: []string{"application"}}}
	imports := []archtest.Import{{Path: "internal/application/service", Line: 4}}
	generated := "bazel-out/darwin_arm64-fastbuild/bin/internal/domain/x.go"

	violations, err := archtest.Evaluate(generated, "domain", imports, layers, rules)

	require.NoError(t, err)
	require.Len(t, violations, 1)
	assert.Equal(t, "internal/domain", violations[0].SourcePkg)
	assert.Equal(t, generated, violations[0].SourceFile)
}

func TestEvaluateReportsTheRootPackageOfAFileAtTheRoot(t *testing.T) {
	layers := map[string][]string{
		"root":        {"*.go"},
		"application": {"internal/application/..."},
	}
	rules := []archtest.Rule{{Name: "no-app", Source: "root", Deny: []string{"application"}}}
	imports := []archtest.Import{{Path: "internal/application/service", Line: 4}}

	violations, err := archtest.Evaluate("main.go", "root", imports, layers, rules)

	require.NoError(t, err)
	require.Len(t, violations, 1)
	assert.Equal(t, ".", violations[0].SourcePkg)
}

func TestEvaluateTellsApartTwoViolationsBetweenTheSameLayers(t *testing.T) {
	layers := map[string][]string{
		"domain":      {"internal/domain/..."},
		"application": {"internal/application/..."},
	}
	rules := []archtest.Rule{{Name: "no-app", Source: "domain", Deny: []string{"application"}}}

	first, err := archtest.Evaluate("internal/domain/order/a.go", "domain", []archtest.Import{{Path: "internal/application/billing", Line: 1}}, layers, rules)
	require.NoError(t, err)
	second, err := archtest.Evaluate("internal/domain/user/b.go", "domain", []archtest.Import{{Path: "internal/application/mail", Line: 1}}, layers, rules)
	require.NoError(t, err)

	require.Len(t, first, 1)
	require.Len(t, second, 1)
	assert.Equal(t, first[0].SourceLayer, second[0].SourceLayer)
	assert.Equal(t, first[0].TargetLayer, second[0].TargetLayer)
	assert.NotEqual(t, first[0].SourcePkg, second[0].SourcePkg)
	assert.NotEqual(t, first[0].TargetPkg, second[0].TargetPkg)
}
