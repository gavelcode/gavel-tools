package archtest_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/archtest"
	"github.com/gavelcode/gavel-tools/lint/sarif"
)

func layeredConfig(detectCycles bool, rules ...archtest.Rule) archtest.Config {
	return archtest.Config{
		Layers: map[string][]string{
			"domain": {"internal/domain/..."},
			"app":    {"internal/app/..."},
			"infra":  {"internal/infra/..."},
		},
		Rules:        rules,
		DetectCycles: detectCycles,
	}
}

func TestAnalyze_ReportsEveryCrossLayerImportWhenDetectingCycles(t *testing.T) {
	config := layeredConfig(true, archtest.Rule{Name: "domain-no-infra", Source: "domain", Deny: []string{"infra"}})
	imports := []archtest.Import{
		{Path: "internal/app/orders", Line: 3},
		{Path: "internal/infra/db", Line: 4},
		{Path: "internal/domain/money", Line: 5},
		{Path: "fmt", Line: 6},
	}

	analysis, err := archtest.Analyze("internal/domain/order/order.go", "domain", imports, config, "")

	require.NoError(t, err)
	assert.Equal(t, []archtest.LayerDependency{
		{SourceLayer: "domain", TargetLayer: "app", SourcePkg: "internal/domain/order", TargetPkg: "internal/app/orders", File: "internal/domain/order/order.go", Line: 3},
		{SourceLayer: "domain", TargetLayer: "infra", SourcePkg: "internal/domain/order", TargetPkg: "internal/infra/db", File: "internal/domain/order/order.go", Line: 4},
	}, analysis.Dependencies)
	require.Len(t, analysis.Violations, 1)
	assert.Equal(t, "internal/infra/db", analysis.Violations[0].TargetPkg)
}

func TestAnalyze_ReportsDependenciesOfALayerNoRuleApplies(t *testing.T) {
	config := layeredConfig(true, archtest.Rule{Name: "domain-no-infra", Source: "domain", Deny: []string{"infra"}})

	analysis, err := archtest.Analyze("internal/infra/db/db.go", "infra", []archtest.Import{{Path: "internal/app/orders", Line: 3}}, config, "")

	require.NoError(t, err)
	assert.Empty(t, analysis.Violations)
	require.Len(t, analysis.Dependencies, 1)
	assert.Equal(t, "infra", analysis.Dependencies[0].SourceLayer)
	assert.Equal(t, "app", analysis.Dependencies[0].TargetLayer)
}

func TestAnalyze_StripsTheModulePrefixFromTargets(t *testing.T) {
	config := layeredConfig(true)

	analysis, err := archtest.Analyze("internal/app/a.go", "app", []archtest.Import{{Path: "example.com/m/internal/domain/money", Line: 2}}, config, "example.com/m")

	require.NoError(t, err)
	require.Len(t, analysis.Dependencies, 1)
	assert.Equal(t, "internal/domain/money", analysis.Dependencies[0].TargetPkg)
}

func TestAnalyze_ReportsNoDependenciesWhenNotDetectingCycles(t *testing.T) {
	config := layeredConfig(false, archtest.Rule{Name: "domain-no-infra", Source: "domain", Deny: []string{"infra"}})

	analysis, err := archtest.Analyze("internal/domain/a.go", "domain", []archtest.Import{{Path: "internal/app/orders", Line: 3}}, config, "")

	require.NoError(t, err)
	assert.Empty(t, analysis.Dependencies)
}

func ambiguousConfig(detectCycles bool) archtest.Config {
	return archtest.Config{
		Layers: map[string][]string{
			"left":  {"shared/x/..."},
			"right": {"shared/x/..."},
			"app":   {"app/..."},
		},
		DetectCycles: detectCycles,
	}
}

func TestAnalyze_AmbiguousTargetIsAnErrorOnlyWhenDetectingCycles(t *testing.T) {
	imports := []archtest.Import{{Path: "shared/x/y", Line: 3}}

	_, err := archtest.Analyze("app/a.go", "app", imports, ambiguousConfig(true), "")
	require.Error(t, err)
	assert.ErrorIs(t, err, archtest.ErrAmbiguousLayer)

	_, err = archtest.Analyze("app/a.go", "app", imports, ambiguousConfig(false), "")
	require.NoError(t, err)
}

func TestConfigResolveLayer_AmbiguityCountsForEveryLayerWhenDetectingCycles(t *testing.T) {
	_, err := ambiguousConfig(true).ResolveLayer("shared/x/y")
	assert.ErrorIs(t, err, archtest.ErrAmbiguousLayer)

	layer, err := ambiguousConfig(false).ResolveLayer("shared/x/y")
	require.NoError(t, err)
	assert.Equal(t, "left", layer)
}

func readRunProperties(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var document struct {
		Runs []map[string]any `json:"runs"`
	}
	require.NoError(t, json.Unmarshal(data, &document))
	require.Len(t, document.Runs, 1)
	properties, _ := document.Runs[0]["properties"].(map[string]any)
	return properties
}

func TestWriteReport_OmitsTheDependenciesWhenNotDetectingCycles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.sarif")
	report := archtest.NewReport(layeredConfig(false))
	report.Add(archtest.Analysis{Dependencies: []archtest.LayerDependency{{SourceLayer: "a", TargetLayer: "b"}}})

	require.NoError(t, archtest.WriteReport(path, "archtest", report, sarif.Successful()))

	assert.Nil(t, readRunProperties(t, path))
}

func TestWriteReport_EmptyListMeansLookedAtAndNone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, archtest.WriteReport(path, "archtest", archtest.NewReport(layeredConfig(true)), sarif.Successful()))

	properties := readRunProperties(t, path)
	dependencies, present := properties["layerDependencies"]
	require.True(t, present)
	assert.Equal(t, []any{}, dependencies)
}

func TestWriteReport_ListsEachPackagePairOnceInAStableOrder(t *testing.T) {
	dependency := func(sourceLayer, targetLayer, sourcePkg, targetPkg, file string, line int) archtest.LayerDependency {
		return archtest.LayerDependency{SourceLayer: sourceLayer, TargetLayer: targetLayer, SourcePkg: sourcePkg, TargetPkg: targetPkg, File: file, Line: line}
	}
	first := archtest.Analysis{Dependencies: []archtest.LayerDependency{
		dependency("b", "a", "b/p", "a/q", "b/p/z.go", 9),
		dependency("a", "b", "a/p", "b/q", "a/p/z.go", 7),
	}}
	second := archtest.Analysis{Dependencies: []archtest.LayerDependency{
		dependency("a", "b", "a/p", "b/q", "a/p/a.go", 12),
		dependency("a", "b", "a/p", "b/q", "a/p/a.go", 3),
		dependency("a", "b", "a/p", "b/other", "a/p/a.go", 4),
	}}
	var outputs []string
	for _, order := range [][]archtest.Analysis{{first, second}, {second, first}} {
		path := filepath.Join(t.TempDir(), "out.sarif")
		report := archtest.NewReport(layeredConfig(true))
		for _, analysis := range order {
			report.Add(analysis)
		}
		require.NoError(t, archtest.WriteReport(path, "archtest", report, sarif.Successful()))
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		outputs = append(outputs, string(data))
	}

	assert.Equal(t, outputs[0], outputs[1])
	path := filepath.Join(t.TempDir(), "out.sarif")
	report := archtest.NewReport(layeredConfig(true))
	report.Add(first)
	report.Add(second)
	require.NoError(t, archtest.WriteReport(path, "archtest", report, sarif.Successful()))
	assert.Equal(t, []any{
		map[string]any{"sourceLayer": "a", "targetLayer": "b", "sourcePkg": "a/p", "targetPkg": "b/other", "file": "a/p/a.go", "line": float64(4)},
		map[string]any{"sourceLayer": "a", "targetLayer": "b", "sourcePkg": "a/p", "targetPkg": "b/q", "file": "a/p/a.go", "line": float64(3)},
		map[string]any{"sourceLayer": "b", "targetLayer": "a", "sourcePkg": "b/p", "targetPkg": "a/q", "file": "b/p/z.go", "line": float64(9)},
	}, readRunProperties(t, path)["layerDependencies"])
}
