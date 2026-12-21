package dddcheck_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/dddcheck"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "architecture.yml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestLoadConfigReadsTheDddSectionAndIgnoresTheRest(t *testing.T) {
	path := writeConfig(t, `
version: 2
layers:
  domain: ["core/domain/..."]
ddd:
  domain: ["core/domain/..."]
  roles:
    aggregates: ["model"]
    services: ["service"]
  kernel: ["core/domain/shared/..."]
  banned_suffixes: ["Record"]
  factories: ["Build"]
  disable: ["D1-role-folder"]
`)

	config, err := dddcheck.LoadConfig(path)

	require.NoError(t, err)
	assert.True(t, config.Enabled())
	assert.Equal(t, []string{"core/domain/..."}, config.Domain)
	assert.Equal(t, []string{"model"}, config.Roles[dddcheck.RoleAggregates])
	assert.Empty(t, config.Roles[dddcheck.RoleValueObjects])
	assert.Equal(t, []string{"core/domain/shared/..."}, config.Kernel)
	assert.Equal(t, []string{"Record"}, config.BannedSuffixes)
	assert.Equal(t, []string{"Build"}, config.Factories)
	assert.Equal(t, []string{"D1-role-folder"}, config.Disable)
}

func TestLoadConfigWithoutADddSectionDeclaresNoDomain(t *testing.T) {
	config, err := dddcheck.LoadConfig(writeConfig(t, "version: 2\nlayers:\n  a: [\"x\"]\n"))

	require.NoError(t, err)
	assert.False(t, config.Enabled())
}

func TestLoadConfigAppliesTheDocumentedDefaults(t *testing.T) {
	config, err := dddcheck.LoadConfig(writeConfig(t, "ddd:\n  domain: [\"core/domain/...\"]\n"))

	require.NoError(t, err)
	assert.Equal(t, []string{"Service", "Util", "Utils", "Helper", "Manager", "Input", "Snapshot", "Search", "Dto"}, config.BannedSuffixes)
	assert.Equal(t, []string{"new", "New", "create", "Create", "from", "From", "parse", "Parse"}, config.Factories)
}

func TestLoadConfigAnExplicitEmptyBannedListBansNothing(t *testing.T) {
	config, err := dddcheck.LoadConfig(writeConfig(t, "ddd:\n  domain: [\"core/domain/...\"]\n  banned_suffixes: []\n"))

	require.NoError(t, err)
	assert.Empty(t, config.BannedSuffixes)
}

func TestLoadConfigRejectsInvalidSections(t *testing.T) {
	cases := map[string]string{
		"empty domain":    "ddd:\n  roles:\n    services: [\"service\"]\n",
		"unknown field":   "ddd:\n  domain: [\"a/...\"]\n  rolez: {}\n",
		"unknown role":    "ddd:\n  domain: [\"a/...\"]\n  roles:\n    entities: [\"x\"]\n",
		"unknown rule id": "ddd:\n  domain: [\"a/...\"]\n  disable: [\"D0-nothing\"]\n",
		"blank pattern":   "ddd:\n  domain: [\"\"]\n",
		"blank kernel":    "ddd:\n  domain: [\"a/...\"]\n  kernel: [\"\"]\n",
		"blank role dir":  "ddd:\n  domain: [\"a/...\"]\n  roles:\n    services: [\" \"]\n",
		"broken yaml":     "ddd: [",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := dddcheck.LoadConfig(writeConfig(t, content))

			require.Error(t, err)
		})
	}
}

func TestLoadConfigRejectsAnUnreadableFile(t *testing.T) {
	_, err := dddcheck.LoadConfig(filepath.Join(t.TempDir(), "missing.yml"))

	require.Error(t, err)
}

func TestInvalidSectionsWrapTheInvalidConfigError(t *testing.T) {
	_, err := dddcheck.LoadConfig(writeConfig(t, "ddd:\n  roles: {}\n"))

	assert.ErrorIs(t, err, dddcheck.ErrInvalidConfig)
}
