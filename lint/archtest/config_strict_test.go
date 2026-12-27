package archtest_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/archtest"
)

func TestLoadConfig_RefusesWhatItDoesNotKnow(t *testing.T) {
	tests := []struct {
		name         string
		yaml         string
		wantContains []string
	}{
		{
			name:         "deny_rules instead of rules",
			yaml:         "layers:\n  domain: [\"internal/domain/...\"]\ndeny_rules:\n  - name: r\n",
			wantContains: []string{"deny_rules", "line 3"},
		},
		{
			name:         "detect_cycle instead of detect_cycles",
			yaml:         "layers:\n  domain: [\"internal/domain/...\"]\ndetect_cycle: true\n",
			wantContains: []string{"detect_cycle", "line 3"},
		},
		{
			name:         "unknown key inside a rule",
			yaml:         "layers:\n  domain: [\"a/...\"]\n  infra: [\"b/...\"]\nrules:\n  - name: r\n    source: domain\n    denies: [infra]\n",
			wantContains: []string{"denies", "line 7"},
		},
		{
			name:         "unknown key inside generic",
			yaml:         "version: 1\nmodule: m\nlayers:\n  domain: [\"a/...\"]\ngeneric:\n  no_cyclic_deps: true\n",
			wantContains: []string{"no_cyclic_deps", "line 6"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := archtest.LoadConfig(writeTestFile(t, testCase.yaml))

			require.Error(t, err)
			assert.ErrorIs(t, err, archtest.ErrInvalidConfig)
			for _, fragment := range testCase.wantContains {
				assert.Contains(t, err.Error(), fragment)
			}
		})
	}
}

func TestLoadConfig_AcceptsTheDDDSection(t *testing.T) {
	path := writeTestFile(t, "layers:\n  domain: [\"a/...\"]\nrules: []\nddd:\n  domain: [\"a/...\"]\n  anything: whatever\n")

	_, err := archtest.LoadConfig(path)

	require.NoError(t, err)
}

func TestLoadConfig_RefusesIncompleteRules(t *testing.T) {
	tests := []struct {
		name         string
		rule         string
		wantContains []string
	}{
		{"without name", "  - source: domain\n    deny: [infra]\n", []string{"rules[0]", "name"}},
		{"with a blank name", "  - name: \" \"\n    source: domain\n    deny: [infra]\n", []string{"rules[0]", "name"}},
		{"without source", "  - name: r\n    deny: [infra]\n", []string{"rules[0]", "source"}},
		{"without deny", "  - name: r\n    source: domain\n", []string{"rules[0]", "deny"}},
		{"with an empty deny", "  - name: r\n    source: domain\n    deny: []\n", []string{"rules[0]", "deny"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			path := writeTestFile(t, "layers:\n  domain: [\"a/...\"]\n  infra: [\"b/...\"]\nrules:\n"+testCase.rule)

			_, err := archtest.LoadConfig(path)

			require.Error(t, err)
			assert.ErrorIs(t, err, archtest.ErrInvalidConfig)
			for _, fragment := range testCase.wantContains {
				assert.Contains(t, err.Error(), fragment)
			}
		})
	}
}
