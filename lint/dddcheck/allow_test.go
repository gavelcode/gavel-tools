package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func publicFieldFile(filePath string) dddcheck.File {
	return dddcheck.File{Path: filePath, Types: []dddcheck.Type{structType("Plate", dddcheck.Field{Name: "Number", Line: 4, Public: true})}}
}

func allowing(rule, path, symbol string) dddcheck.Config {
	config := contextConfig()
	config.Allow = []dddcheck.Allowance{{Rule: rule, Path: path, Symbol: symbol, Reason: "because"}}
	return config
}

func TestAllowSilencesARuleForAPathPattern(t *testing.T) {
	config := allowing("D2-public-field", "core/casefile/domain/aggregates/legacy/...", "")

	requireNone(t, config, publicFieldFile("core/casefile/domain/aggregates/legacy/plate.go"))
	assert.Equal(t, []string{"D2-public-field:Plate"}, check(t, config, publicFieldFile("core/casefile/domain/aggregates/plate/plate.go")))
}

func TestAllowOnlySilencesTheRuleItNames(t *testing.T) {
	config := allowing("D6-banned-name", "core/casefile/domain/aggregates/legacy/...", "")

	assert.Equal(t, []string{"D2-public-field:Plate"}, check(t, config, publicFieldFile("core/casefile/domain/aggregates/legacy/plate.go")))
}

func TestAllowWithASymbolSilencesOnlyThatSymbol(t *testing.T) {
	config := allowing("D2-public-field", "core/casefile/domain/aggregates/legacy/...", "Plate")
	other := dddcheck.File{
		Path:  "core/casefile/domain/aggregates/legacy/other.go",
		Types: []dddcheck.Type{structType("Other", dddcheck.Field{Name: "Number", Line: 4, Public: true})},
	}

	assert.Equal(t, []string{"D2-public-field:Other"}, check(t, config, publicFieldFile("core/casefile/domain/aggregates/legacy/plate.go"), other))
}

func TestAllowAppliesToTheContextRulesToo(t *testing.T) {
	config := allowing("D12-foreign-context", "core/casefile/application/open/...", "")

	requireNone(t, config, importing("core/casefile/application/open/handler.go", "core/iam/domain/aggregates/user"))
	assert.NotEmpty(t, check(t, config, importing("core/casefile/application/close/handler.go", "core/iam/domain/aggregates/user")))
}

func TestAllowMayNameOneFile(t *testing.T) {
	config := allowing("D2-public-field", "core/casefile/domain/aggregates/legacy/plate.go", "")

	requireNone(t, config, publicFieldFile("core/casefile/domain/aggregates/legacy/plate.go"))
}
