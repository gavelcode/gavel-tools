package dddcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func TestLoadConfigRefusesATopLevelKeyNobodyReads(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		key  string
		line string
	}{
		{"a misspelt ddd section", "layers:\n  domain: [\"a/...\"]\ndd:\n  domain: [\"a/...\"]\n", "dd", "line 3"},
		{"a capitalised ddd section", "DDD:\n  domain: [\"a/...\"]\n", "DDD", "line 1"},
		{"a misspelt rules key", "layers:\n  domain: [\"a/...\"]\ndeny_rules: []\nddd:\n  domain: [\"a/...\"]\n", "deny_rules", "line 3"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := dddcheck.LoadConfig(writeConfig(t, testCase.yaml))

			require.Error(t, err)
			assert.ErrorIs(t, err, dddcheck.ErrInvalidConfig)
			assert.Contains(t, err.Error(), testCase.key)
			assert.Contains(t, err.Error(), testCase.line)
		})
	}
}

func TestLoadConfigAcceptsEveryKeyArchtestReads(t *testing.T) {
	path := writeConfig(t, "version: 1\nmodule: m\nlayers:\n  domain: [\"a/...\"]\nrules: []\ndetect_cycles: true\ngeneric:\n  no_circular_deps: true\n")

	config, err := dddcheck.LoadConfig(path)

	require.NoError(t, err)
	assert.False(t, config.Enabled())
}
