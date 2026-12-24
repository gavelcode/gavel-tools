package archtest_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/archtest"
)

func resolved(t *testing.T, path string, layers map[string][]string) string {
	t.Helper()
	var rules []archtest.Rule
	for name := range layers {
		rules = append(rules, archtest.Rule{Name: name, Source: name, Deny: []string{name}})
	}
	layer, err := archtest.ResolveLayer(path, layers, rules)
	require.NoError(t, err)
	return layer
}

func TestMatchLayer(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		layers map[string][]string
		want   string
	}{
		{
			name: "exactDirectoryMatchWithRecursiveSuffix",
			path: "internal/domain",
			layers: map[string][]string{
				"domain": {"internal/domain/..."},
			},
			want: "domain",
		},
		{
			name: "recursiveMatchForNestedFile",
			path: "internal/domain/order/order.go",
			layers: map[string][]string{
				"domain": {"internal/domain/..."},
			},
			want: "domain",
		},
		{
			name: "noMatchForUnrelatedPath",
			path: "internal/other/foo.go",
			layers: map[string][]string{
				"domain":      {"internal/domain/..."},
				"application": {"internal/application/..."},
			},
			want: "",
		},
		{
			name: "doubleWildcardMatchesMultipleSegments",
			path: "src/main/java/com/example/domain/Order.java",
			layers: map[string][]string{
				"domain": {"src/main/java/**/domain/..."},
			},
			want: "domain",
		},
		{
			name: "doubleWildcardWithDeeperNesting",
			path: "src/main/java/com/example/deep/domain/model/Entity.java",
			layers: map[string][]string{
				"domain": {"src/main/java/**/domain/..."},
			},
			want: "domain",
		},
		{
			name: "multipleLayersMatchReturnsOneOfThem",
			path: "internal/domain/model.go",
			layers: map[string][]string{
				"layerA": {"internal/domain/..."},
				"layerB": {"internal/other/..."},
			},
			want: "layerA",
		},
		{
			name: "prefixOverlapWithoutSeparatorDoesNotMatch",
			path: "internal/domain_extra/foo.go",
			layers: map[string][]string{
				"domain": {"internal/domain/..."},
			},
			want: "",
		},
		{
			name:   "emptyLayersReturnsEmpty",
			path:   "internal/domain/model.go",
			layers: map[string][]string{},
			want:   "",
		},
		{
			name: "exactPatternWithoutRecursiveSuffix",
			path: "internal/domain",
			layers: map[string][]string{
				"domain": {"internal/domain"},
			},
			want: "domain",
		},
		{
			name: "exactPatternDoesNotMatchSubpath",
			path: "internal/domain/sub",
			layers: map[string][]string{
				"domain": {"internal/domain"},
			},
			want: "",
		},
		{
			name: "doubleWildcardNoMatchReturnsFalse",
			path: "src/main/java/com/example/service/Order.java",
			layers: map[string][]string{
				"domain": {"src/main/java/**/domain/..."},
			},
			want: "",
		},
		{
			name: "wildcardPatternExactSegmentMatch",
			path: "src/domain",
			layers: map[string][]string{
				"domain": {"src/**/domain"},
			},
			want: "domain",
		},
		{
			name: "wildcardPatternExhaustsPathBeforePattern",
			path: "src",
			layers: map[string][]string{
				"domain": {"src/**/domain/model"},
			},
			want: "",
		},
		{
			name: "wildcardPatternWithTrailingRecursiveSuffix",
			path: "src/main/java/domain/deep/nested",
			layers: map[string][]string{
				"domain": {"src/**/domain/..."},
			},
			want: "domain",
		},
		{
			name: "patternExhaustedBeforePath",
			path: "internal/domain/sub/pkg",
			layers: map[string][]string{
				"domain": {"internal/domain"},
			},
			want: "",
		},
		{
			name: "wildcardThenRecursiveSuffixAfterPathExhausted",
			path: "src/main/domain",
			layers: map[string][]string{
				"domain": {"src/**/domain/..."},
			},
			want: "domain",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolved(t, tt.path, tt.layers)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestMatchLayer_OverlappingPatternsPickMostSpecificDeterministically(t *testing.T) {
	layers := map[string][]string{
		"users":        {"**/com/acme/users/..."},
		"users-domain": {"**/com/acme/users/domain/..."},
	}

	for i := 0; i < 200; i++ {
		require.Equal(t, "users-domain", resolved(t, "core/com/acme/users/domain/model", layers), "call %d", i)
		require.Equal(t, "users", resolved(t, "core/com/acme/users/infra", layers), "call %d", i)
	}
}

func TestMatchLayer_LongerLiteralPatternBeatsWildcardPrefix(t *testing.T) {
	layers := map[string][]string{
		"wide":   {"**/domain/..."},
		"narrow": {"com/acme/users/domain/..."},
	}

	for i := 0; i < 200; i++ {
		require.Equal(t, "narrow", resolved(t, "com/acme/users/domain/model", layers), "call %d", i)
	}
}

func domainAndContexts() (map[string][]string, []archtest.Rule) {
	layers := map[string][]string{
		"contexts": {"core/casefile/..."},
		"domain":   {"core/**/domain/..."},
	}
	rules := []archtest.Rule{{Name: "domain-imports-nothing", Source: "domain", Deny: []string{"infrastructure"}}}
	return layers, rules
}

func TestResolveLayerFailsWhenTwoLayersClaimAPathEqually(t *testing.T) {
	layers, rules := domainAndContexts()

	layer, err := archtest.ResolveLayer("core/casefile/domain/aggregates", layers, rules)

	require.Error(t, err)
	assert.Empty(t, layer)
	require.ErrorIs(t, err, archtest.ErrAmbiguousLayer)
	var ambiguous *archtest.AmbiguousLayerError
	require.ErrorAs(t, err, &ambiguous)
	assert.Equal(t, "core/casefile/domain/aggregates", ambiguous.Path)
	assert.Equal(t, []archtest.LayerClaim{
		{Layer: "contexts", Patterns: []string{"core/casefile/..."}},
		{Layer: "domain", Patterns: []string{"core/**/domain/..."}},
	}, ambiguous.Claims)
	assert.Contains(t, err.Error(), "core/casefile/domain/aggregates")
	assert.Contains(t, err.Error(), "contexts (core/casefile/...)")
	assert.Contains(t, err.Error(), "domain (core/**/domain/...)")
	assert.Contains(t, err.Error(), "more specific")
}

func TestResolveLayerListsEveryLayerOfAThreeWayTieInOrder(t *testing.T) {
	layers := map[string][]string{
		"zeta":  {"com/acme/..."},
		"alpha": {"com/acme/..."},
		"mid":   {"com/acme/..."},
	}
	rules := []archtest.Rule{{Name: "r", Source: "mid", Deny: []string{"alpha"}}}

	for call := 0; call < 100; call++ {
		_, err := archtest.ResolveLayer("com/acme/x", layers, rules)

		require.EqualError(t, err, `ambiguous layer: path "com/acme/x" is claimed equally by layers alpha (com/acme/...), mid (com/acme/...) and zeta (com/acme/...): one of the patterns must be more specific`)
	}
}

func TestResolveLayerIgnoresATieNoRuleCanTouch(t *testing.T) {
	layers := map[string][]string{
		"zeta":  {"com/acme/..."},
		"alpha": {"com/acme/..."},
	}
	rules := []archtest.Rule{{Name: "r", Source: "other", Deny: []string{"another"}}}

	for call := 0; call < 100; call++ {
		layer, err := archtest.ResolveLayer("com/acme/x", layers, rules)

		require.NoError(t, err)
		require.Equal(t, "alpha", layer)
	}
}

func TestResolveLayerFailsWhenOnlyOneOfTheTiedLayersIsADeniedTarget(t *testing.T) {
	layers := map[string][]string{"alpha": {"com/acme/..."}, "beta": {"com/acme/..."}}
	rules := []archtest.Rule{{Name: "r", Source: "elsewhere", Deny: []string{"beta"}}}

	_, err := archtest.ResolveLayer("com/acme/x", layers, rules)

	require.ErrorIs(t, err, archtest.ErrAmbiguousLayer)
}

func TestResolveLayerOneLayerMatchingWithSeveralPatternsIsNotATie(t *testing.T) {
	layers := map[string][]string{"domain": {"core/**/domain/...", "internal/domain/..."}, "other": {"x/..."}}
	rules := []archtest.Rule{{Name: "r", Source: "domain", Deny: []string{"other"}}}

	layer, err := archtest.ResolveLayer("internal/domain/model", layers, rules)

	require.NoError(t, err)
	assert.Equal(t, "domain", layer)
}

func TestResolveLayerAMoreSpecificPatternIsNotATie(t *testing.T) {
	layers := map[string][]string{"contexts": {"core/casefile/..."}, "domain": {"core/casefile/domain/..."}}
	rules := []archtest.Rule{{Name: "r", Source: "domain", Deny: []string{"contexts"}}}

	layer, err := archtest.ResolveLayer("core/casefile/domain/aggregates", layers, rules)

	require.NoError(t, err)
	assert.Equal(t, "domain", layer)
}

func TestResolveLayerAPathNoLayerClaimsHasNoLayerAndNoError(t *testing.T) {
	layers, rules := domainAndContexts()

	layer, err := archtest.ResolveLayer("apps/cli/main", layers, rules)

	require.NoError(t, err)
	assert.Empty(t, layer)
}

func TestMatchesTellsWhetherAnyPatternSelectsThePath(t *testing.T) {
	assert.True(t, archtest.Matches("core/casefile/domain", []string{"x/...", "core/**/domain/..."}))
	assert.False(t, archtest.Matches("core/casefile/application", []string{"x/...", "core/**/domain/..."}))
	assert.False(t, archtest.Matches("core/casefile/domain", nil))
}
