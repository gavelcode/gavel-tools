package wrapper_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/lang/go/dddcheck/wrapper"
)

const domainConfig = "ddd:\n  domain: [\"core/domain/...\"]\n  roles:\n    aggregates: [\"model\"]\n"

func write(t *testing.T, root, name, content string) string {
	t.Helper()
	path := filepath.Join(root, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func inWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	original, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(root))
	t.Cleanup(func() { require.NoError(t, os.Chdir(original)) })
	return root
}

func TestMainReportsADomainViolationWithItsRelativePathAndLine(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, ".gavel/architecture.yml", domainConfig)
	write(t, root, "core/domain/model/plate.go", "package model\n\ntype Plate struct {\n\tNumber string\n}\n")
	out := filepath.Join(root, "out", "report.sarif")

	code := wrapper.Main([]string{"--config", ".gavel/architecture.yml", "--out", out, "core/domain/model/plate.go"})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), "D2-public-field")
	assert.Contains(t, string(data), `"uri": "core/domain/model/plate.go"`)
	assert.Contains(t, string(data), `"startLine": 3`)
	assert.Contains(t, string(data), `"executionSuccessful": true`)
}

func TestMainWritesEmptyResultsForACleanDomain(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", domainConfig)
	write(t, root, "core/domain/model/plate.go", "package model\n\ntype Plate struct{ number string }\n")
	out := filepath.Join(root, "report.sarif")

	code := wrapper.Main([]string{"--config", "arch.yml", "--out", out, "core/domain/model/plate.go"})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"results": []`)
}

func TestMainWithoutADddSectionSucceedsWithNoFindings(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", "version: 2\n")
	write(t, root, "core/domain/model/plate.go", "package model\n\ntype Plate struct{ Number string }\n")
	out := filepath.Join(root, "report.sarif")

	code := wrapper.Main([]string{"--config", "arch.yml", "--out", out, "core/domain/model/plate.go"})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"results": []`)
	assert.Contains(t, string(data), `"executionSuccessful": true`)
}

func TestMainRecordsUnreadableAndUnparsableFilesAsAFailedInvocation(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", domainConfig)
	write(t, root, "core/domain/model/broken.go", "package model\n\nfunc (")
	out := filepath.Join(root, "report.sarif")

	code := wrapper.Main([]string{"--config", "arch.yml", "--out", out, "core/domain/model/broken.go", "core/domain/model/missing.go"})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
	assert.Contains(t, string(data), "could not analyze core/domain/model/broken.go")
	assert.Contains(t, string(data), "could not read core/domain/model/missing.go")
}

func TestMainFailsOnAnInvalidConfig(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", "ddd:\n  roles: {}\n")
	write(t, root, "plate.go", "package model\n")

	code := wrapper.Main([]string{"--config", "arch.yml", "--out", filepath.Join(root, "report.sarif"), "plate.go"})

	assert.Equal(t, 1, code)
}

func TestMainFailsOnAMissingConfigFile(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "plate.go", "package model\n")

	code := wrapper.Main([]string{"--config", "absent.yml", "--out", filepath.Join(root, "report.sarif"), "plate.go"})

	assert.Equal(t, 1, code)
}

func TestMainReportsUsageErrors(t *testing.T) {
	cases := map[string][]string{
		"no config": {"--out", "report.sarif", "plate.go"},
		"no out":    {"--config", "arch.yml", "plate.go"},
		"no files":  {"--config", "arch.yml", "--out", "report.sarif"},
		"bad flag":  {"--nope"},
	}
	for name, arguments := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, 2, wrapper.Main(arguments))
		})
	}
}

func TestMainFailsWhenTheReportCannotBeWritten(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", domainConfig)
	write(t, root, "plate.go", "package model\n")
	blocker := write(t, root, "blocker", "")

	code := wrapper.Main([]string{"--config", "arch.yml", "--out", filepath.Join(blocker, "report.sarif"), "plate.go"})

	assert.Equal(t, 1, code)
}

func TestMainFailsWhenTheReportPathIsADirectory(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", domainConfig)
	write(t, root, "plate.go", "package model\n")
	require.NoError(t, os.Mkdir(filepath.Join(root, "report.sarif"), 0o750))

	code := wrapper.Main([]string{"--config", "arch.yml", "--out", filepath.Join(root, "report.sarif"), "plate.go"})

	assert.Equal(t, 1, code)
}

const contextsConfig = `ddd:
  contexts:
    casefile: {path: "core/casefile/...", tables: [casefiles]}
    iam: {path: "core/iam/...", tables: [iam_users]}
`

const foreignSource = "package open\n\nimport \"example.test/app/core/iam/domain/aggregates/user\"\n\nconst find = \"SELECT id FROM iam_users\"\n"

func TestMainStripsTheModulePrefixFromImportsSoContextsCanBeMatched(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", contextsConfig)
	write(t, root, "core/casefile/application/open/handler.go", foreignSource)
	out := filepath.Join(root, "report.sarif")

	code := wrapper.Main([]string{"--config", "arch.yml", "--module-prefix", "example.test/app", "--out", out, "core/casefile/application/open/handler.go"})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), "D12-foreign-context")
	assert.Contains(t, string(data), "core/iam/domain/aggregates/user")
	assert.Contains(t, string(data), "D14-foreign-table")
}

func TestMainFallsBackToTheModuleOfGoModWhenNoPrefixIsGiven(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "go.mod", "module example.test/app\n\ngo 1.25\n")
	write(t, root, "arch.yml", contextsConfig)
	write(t, root, "core/casefile/application/open/handler.go", foreignSource)
	out := filepath.Join(root, "report.sarif")

	code := wrapper.Main([]string{"--config", "arch.yml", "--out", out, "core/casefile/application/open/handler.go"})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), "D12-foreign-context")
}

func TestMainReportsTheSameBytesWhateverTheOrderOfTheFiles(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", contextsConfig)
	first := write(t, root, "core/casefile/application/open/handler.go", foreignSource)
	second := write(t, root, "core/casefile/application/close/handler.go", strings.Replace(foreignSource, "package open", "package close", 1))
	forward, backward := filepath.Join(root, "forward.sarif"), filepath.Join(root, "backward.sarif")

	require.Equal(t, 0, wrapper.Main([]string{"--config", "arch.yml", "--module-prefix", "example.test/app", "--out", forward, first, second}))
	require.Equal(t, 0, wrapper.Main([]string{"--config", "arch.yml", "--module-prefix", "example.test/app", "--out", backward, second, first}))

	left, err := os.ReadFile(forward)
	require.NoError(t, err)
	right, err := os.ReadFile(backward)
	require.NoError(t, err)
	assert.Equal(t, string(left), string(right))
}

func TestMainReportsAFunctionOfTheUserInterfaceThatRunsTwoUseCases(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", "ddd:\n  application: [\"core/application/...\"]\n  userinterface: [\"core/userinterface/...\"]\n")
	source := "package api\n\nimport (\n\t\"example.test/app/core/application/open\"\n\t\"example.test/app/core/application/close\"\n)\n\n" +
		"func Both() {\n\topen.NewHandler().Execute()\n\tclose.NewHandler().Execute()\n}\n"
	write(t, root, "core/userinterface/api/api.go", source)
	out := filepath.Join(root, "report.sarif")

	code := wrapper.Main([]string{"--config", "arch.yml", "--module-prefix", "example.test/app", "--out", out, "core/userinterface/api/api.go"})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), "D21-interface-runs-several-use-cases")
	assert.Contains(t, string(data), `"startLine": 8`)
}

func TestMainReportsALoaderThatChecksLessThanTheCreatorOnTheLineOfTheLoader(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", "ddd:\n  domain: [\"core/domain/...\"]\n")
	source := "package user\n\nimport \"errors\"\n\ntype User struct{ email string }\n\n" +
		"func NewUser(email string) (User, error) {\n\tif email == \"\" {\n\t\treturn User{}, errors.New(\"email\")\n\t}\n\treturn User{email: email}, nil\n}\n\n" +
		"func ReconstituteUser(email string) (User, error) {\n\treturn User{email: email}, nil\n}\n"
	write(t, root, "core/domain/user/user.go", source)
	out := filepath.Join(root, "report.sarif")

	code := wrapper.Main([]string{"--config", "arch.yml", "--module-prefix", "example.test/app", "--out", out, "core/domain/user/user.go"})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(data), "D23-loading-checks-less")
	assert.Contains(t, string(data), "ReconstituteUser(email)")
	assert.Contains(t, string(data), `"startLine": 14`)
}

func TestMainDoesNotReportALoaderThatChecksTheSameFieldsThroughHelpersAndAMethod(t *testing.T) {
	root := inWorkspace(t)
	write(t, root, "arch.yml", "ddd:\n  domain: [\"core/domain/...\"]\n")
	source := "package user\n\nimport (\n\t\"errors\"\n\t\"strings\"\n)\n\n" +
		"type User struct{ email, name string }\n\n" +
		"func NewUser(email, name string) (User, error) {\n\tcreated := User{email: email, name: strings.TrimSpace(name)}\n\tif err := created.check(); err != nil {\n\t\treturn User{}, err\n\t}\n\tif err := validate(email); err != nil {\n\t\treturn User{}, err\n\t}\n\treturn created, nil\n}\n\n" +
		"func ReconstituteUser(email, name string) (User, error) {\n\tif strings.Count(email, \"@\") > 5 {\n\t\treturn User{}, errors.New(\"email\")\n\t}\n\tstored := User{email: email, name: name}\n\tif err := stored.check(); err != nil {\n\t\treturn User{}, err\n\t}\n\treturn stored, nil\n}\n\n" +
		"func validate(email string) error {\n\tif email == \"\" {\n\t\treturn errors.New(\"email\")\n\t}\n\treturn nil\n}\n\n" +
		"func (u *User) check() error {\n\tif u.name == \"\" {\n\t\treturn errors.New(\"name\")\n\t}\n\treturn nil\n}\n"
	write(t, root, "core/domain/user/user.go", source)
	out := filepath.Join(root, "report.sarif")

	code := wrapper.Main([]string{"--config", "arch.yml", "--module-prefix", "example.test/app", "--out", out, "core/domain/user/user.go"})

	assert.Equal(t, 0, code)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "D23-loading-checks-less")
}
