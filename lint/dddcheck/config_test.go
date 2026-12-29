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

const contextsSection = `
ddd:
  domain: ["core/**/domain/..."]
  application: ["core/**/application/..."]
  infrastructure: ["core/**/infrastructure/..."]
  contexts:
    iam:      {path: "core/iam/...",      tables: [iam_users]}
    casefile: {path: "core/casefile/...", tables: [casefiles, evidences]}
  published: ["core/iam/domain/valueobjects/..."]
  context_free: ["core/platform/..."]
  messages: [Command]
  allow:
    - {rule: D11-query-loads-aggregates, path: "core/project/application/getpolicy/...", symbol: getpolicy, reason: "it feeds a judgement"}
`

func TestLoadConfigReadsContextsApplicationAndAllowances(t *testing.T) {
	config, err := dddcheck.LoadConfig(writeConfig(t, contextsSection))

	require.NoError(t, err)
	assert.Equal(t, []string{"core/**/application/..."}, config.Application)
	assert.Equal(t, []string{"core/**/infrastructure/..."}, config.Infrastructure)
	assert.Equal(t, []string{"core/iam/domain/valueobjects/..."}, config.Published)
	assert.Equal(t, []string{"core/platform/..."}, config.ContextFree)
	assert.Equal(t, []string{"Command"}, config.Messages)
	assert.Equal(t, []dddcheck.Context{
		{Name: "casefile", Path: "core/casefile/...", Tables: []string{"casefiles", "evidences"}},
		{Name: "iam", Path: "core/iam/...", Tables: []string{"iam_users"}},
	}, config.Contexts)
	assert.Equal(t, []dddcheck.Allowance{{
		Rule: "D11-query-loads-aggregates", Path: "core/project/application/getpolicy/...",
		Symbol: "getpolicy", Reason: "it feeds a judgement",
	}}, config.Allow)
}

func TestLoadConfigDefaultsTheMessageTypesToCommandAndQuery(t *testing.T) {
	config, err := dddcheck.LoadConfig(writeConfig(t, "ddd:\n  domain: [\"core/domain/...\"]\n"))

	require.NoError(t, err)
	assert.Equal(t, []string{"Command", "Query"}, config.Messages)
	assert.Empty(t, config.Contexts)
	assert.Empty(t, config.Allow)
}

func TestLoadConfigAcceptsContextsWithoutADomain(t *testing.T) {
	config, err := dddcheck.LoadConfig(writeConfig(t, "ddd:\n  contexts:\n    a: {path: \"a/...\"}\n"))

	require.NoError(t, err)
	assert.True(t, config.Enabled())
}

func TestLoadConfigNormalisesDeclaredTables(t *testing.T) {
	config, err := dddcheck.LoadConfig(writeConfig(t, "ddd:\n  contexts:\n    a: {path: \"a/...\", tables: [Public.Users, '\"Orders\"']}\n"))

	require.NoError(t, err)
	assert.Equal(t, []string{"orders", "users"}, config.Contexts[0].Tables)
}

func TestLoadConfigRejectsInvalidContextRules(t *testing.T) {
	const head = "ddd:\n  domain: [\"a/...\"]\n"
	cases := map[string]string{
		"blank context path":    head + "  contexts:\n    a: {path: \" \"}\n",
		"missing context path":  head + "  contexts:\n    a: {tables: [t]}\n",
		"blank table":           head + "  contexts:\n    a: {path: \"a/...\", tables: [\" \"]}\n",
		"table of two contexts": head + "  contexts:\n    a: {path: \"a/...\", tables: [t]}\n    b: {path: \"b/...\", tables: [T]}\n",
		"path of two contexts":  head + "  contexts:\n    a: {path: \"a/...\"}\n    b: {path: \"a/...\"}\n",
		"unknown context field": head + "  contexts:\n    a: {path: \"a/...\", schema: s}\n",
		"blank application":     head + "  application: [\"\"]\n",
		"blank infrastructure":  head + "  infrastructure: [\"\"]\n",
		"blank published":       head + "  published: [\"\"]\n",
		"blank context free":    head + "  context_free: [\"\"]\n",
		"blank message":         head + "  messages: [\"\"]\n",
		"allow unknown rule":    head + "  allow:\n    - {rule: D0-none, path: \"a/...\", reason: why}\n",
		"allow without reason":  head + "  allow:\n    - {rule: D1-role-folder, path: \"a/...\"}\n",
		"allow blank reason":    head + "  allow:\n    - {rule: D1-role-folder, path: \"a/...\", reason: \" \"}\n",
		"allow without path":    head + "  allow:\n    - {rule: D1-role-folder, reason: why}\n",
		"allow unknown field":   head + "  allow:\n    - {rule: D1-role-folder, path: \"a/...\", reason: why, until: never}\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := dddcheck.LoadConfig(writeConfig(t, content))

			require.ErrorIs(t, err, dddcheck.ErrInvalidConfig)
		})
	}
}

func TestLoadConfigAcceptsTheNewRuleIdsInDisable(t *testing.T) {
	ids := []string{
		"D10-raw-identity", "D11-query-loads-aggregates", "D12-foreign-context", "D13-context-in-shared-code",
		"D14-foreign-table", "D15-aggregate-setter", "D16-service-persists", "D17-exposed-collection",
		"D18-aggregate-uses-aggregate", "D19-several-aggregates-in-a-use-case",
		"D20-query-writes", "D21-interface-runs-several-use-cases", "D22-sql-decides", "D23-loading-checks-less",
	}
	for _, id := range ids {
		_, err := dddcheck.LoadConfig(writeConfig(t, "ddd:\n  domain: [\"a/...\"]\n  disable: ["+id+"]\n"))

		require.NoError(t, err, id)
	}
}

func TestLoadConfigReadsTheUserInterfaceAndTheEntryMethods(t *testing.T) {
	config, err := dddcheck.LoadConfig(writeConfig(t, "ddd:\n  domain: [\"a/...\"]\n  userinterface: [\"a/ui/...\"]\n"))

	require.NoError(t, err)
	assert.Equal(t, []string{"a/ui/..."}, config.UserInterface)
	assert.Equal(t, []string{"Execute", "Handle"}, config.EntryMethods)

	config, err = dddcheck.LoadConfig(writeConfig(t, "ddd:\n  domain: [\"a/...\"]\n  entry_methods: [Run]\n"))

	require.NoError(t, err)
	assert.Equal(t, []string{"Run"}, config.EntryMethods)
}

func TestLoadConfigRejectsBlankUserInterfaceAndEntryMethods(t *testing.T) {
	for _, content := range []string{
		"ddd:\n  domain: [\"a/...\"]\n  userinterface: [\"\"]\n",
		"ddd:\n  domain: [\"a/...\"]\n  entry_methods: [\" \"]\n",
	} {
		_, err := dddcheck.LoadConfig(writeConfig(t, content))

		require.ErrorIs(t, err, dddcheck.ErrInvalidConfig)
	}
}

func TestLoadConfigReadsTheLoadersAndKeepsTheDefaultsWhenAbsent(t *testing.T) {
	config, err := dddcheck.LoadConfig(writeConfig(t, "ddd:\n  domain: [\"a/...\"]\n"))

	require.NoError(t, err)
	assert.Equal(t, []string{"Reconstitute", "reconstitute", "Restore", "restore", "Rehydrate", "rehydrate"}, config.Loaders)

	config, err = dddcheck.LoadConfig(writeConfig(t, "ddd:\n  domain: [\"a/...\"]\n  loaders: [Load, Hydrate]\n"))

	require.NoError(t, err)
	assert.Equal(t, []string{"Load", "Hydrate"}, config.Loaders)
}

func TestLoadConfigRejectsABlankLoader(t *testing.T) {
	_, err := dddcheck.LoadConfig(writeConfig(t, "ddd:\n  domain: [\"a/...\"]\n  loaders: [\" \"]\n"))

	require.ErrorIs(t, err, dddcheck.ErrInvalidConfig)
}
