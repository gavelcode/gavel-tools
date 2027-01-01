package wrapper_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/archtest/wrapper"
)

const labLayers = `layers:
  domain:
    - app/src/domain/...
    - dom/...
  infrastructure:
    - app/src/infrastructure/...
    - infra/...
    - flat/storage/...
rules:
  - name: domain-imports-nothing
    source: domain
    deny: [infrastructure]
`

type outcome struct {
	violations []string
	failures   []string
	exit       int
}

func check(t *testing.T, layers string, files map[string]string, arguments ...string) outcome {
	t.Helper()
	dir := t.TempDir()
	names := make([]string, 0, len(files))
	for name, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
		names = append(names, name)
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "arch.yml"), []byte(layers), 0o644))
	original, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(original) })
	sources := []string{}
	for _, name := range names {
		if strings.HasSuffix(name, ".rs") {
			sources = append(sources, name)
		}
	}
	command := append([]string{"--config", "arch.yml", "--out", "out.sarif"}, arguments...)
	exit := wrapper.Main(append(command, sources...))
	return readOutcome(t, exit)
}

func readOutcome(t *testing.T, exit int) outcome {
	t.Helper()
	data, err := os.ReadFile("out.sarif")
	require.NoError(t, err)
	var document struct {
		Runs []struct {
			Results []struct {
				RuleID    string `json:"ruleId"`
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
				Message struct {
					Text string `json:"text"`
				} `json:"message"`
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
	result := outcome{exit: exit}
	for _, found := range document.Runs[0].Results {
		location := found.Locations[0].PhysicalLocation
		result.violations = append(result.violations, fmt.Sprintf("%s:%d", location.ArtifactLocation.URI, location.Region.StartLine))
	}
	for _, invocation := range document.Runs[0].Invocations {
		for _, note := range invocation.Notifications {
			result.failures = append(result.failures, note.Message.Text)
		}
	}
	return result
}

func appCrate(domain map[string]string) map[string]string {
	declarations := ""
	files := map[string]string{
		"app/src/lib.rs":                "pub mod domain; pub mod infrastructure;",
		"app/src/infrastructure/mod.rs": "pub mod db;",
		"app/src/infrastructure/db.rs":  "pub struct Db; pub fn connect() {}",
	}
	for name, source := range domain {
		declarations += "pub mod " + name + ";\n"
		files["app/src/domain/"+name+".rs"] = source
	}
	files["app/src/domain.rs"] = declarations
	return files
}

func TestTheForbiddenDependencyIsFoundWhereverItIsWritten(t *testing.T) {
	sources := map[string]string{
		"use":             "use crate::infrastructure::db::Db; pub fn f(_: Db) {}",
		"body":            "pub fn f() { crate::infrastructure::db::connect(); }",
		"after_attribute": "#[allow(unused_imports)] use crate::infrastructure::db::Db;",
		"inline_super":    "pub mod inner {\n    use super::super::super::infrastructure::db::Db;\n}",
		"alias_of_root":   "use crate as root;\npub fn f() { root::infrastructure::db::connect(); }",
		"glob_of_root":    "use crate::*;\npub fn f() { infrastructure::db::connect(); }",
		"attribute":       "#[path = \"../infrastructure/db.rs\"]\npub mod stolen;",
		"nested_comment":  "/* a /* b */ use nothing; */\nuse crate::infrastructure::db::Db;",
		"clean_text":      "pub const S: &str = \"\nuse crate::infrastructure::db::Db;\n\";",
		"clean_own_child": "pub mod infrastructure { pub fn x() {} }\npub fn f() { infrastructure::x(); }",
	}
	files := appCrate(sources)
	expected := []string{
		"app/src/domain/after_attribute.rs:1", "app/src/domain/alias_of_root.rs:2", "app/src/domain/attribute.rs:2",
		"app/src/domain/body.rs:1", "app/src/domain/glob_of_root.rs:2", "app/src/domain/inline_super.rs:2",
		"app/src/domain/nested_comment.rs:2", "app/src/domain/use.rs:1",
	}

	result := check(t, labLayers, files, "--package", "app", "--root", "app/src/lib.rs")

	assert.ElementsMatch(t, expected, result.violations)
	assert.Equal(t, 0, result.exit)
	assert.Empty(t, result.failures)
}

func TestTheFileOfAModuleDeclaredNextToItsDirectoryIsChecked(t *testing.T) {
	files := appCrate(nil)
	files["app/src/domain.rs"] = "use crate::infrastructure::db::Db;\n"

	result := check(t, labLayers, files, "--package", "app", "--root", "app/src/lib.rs")

	assert.Equal(t, []string{"app/src/domain.rs:1"}, result.violations)
}

func TestADependencyReachedThroughABindingIsReportedOnce(t *testing.T) {
	files := map[string]string{
		"dom/src/lib.rs": "use infra::Db;\npub fn f() { Db::new(); }\npub fn g() { infra::connect(); }",
	}

	result := check(t, labLayers, files, "--package", "dom", "--root", "dom/src/lib.rs", "--crate", "infra=infra/src")

	assert.Equal(t, []string{"dom/src/lib.rs:1", "dom/src/lib.rs:3"}, result.violations)
}

func TestABindingIntoAnotherLayerThroughAllowedModuleIsStillReported(t *testing.T) {
	layers := "layers:\n  platform:\n    - src/platform/...\n  infra:\n    - src/platform/infrastructure/...\n  app:\n    - src/app/...\nrules:\n  - name: app-not-infra\n    source: app\n    deny: [infra]\n"
	files := map[string]string{
		"src/lib.rs":                     "mod app; mod platform;",
		"src/app.rs":                     "use crate::platform;\npub fn f() { platform::infrastructure::x(); }",
		"src/platform.rs":                "pub mod infrastructure;",
		"src/platform/infrastructure.rs": "pub fn x() {}",
	}

	result := check(t, layers, files, "--root", "src/lib.rs")

	assert.Equal(t, []string{"src/app.rs:2"}, result.violations)
}

func TestTheSamePlaceIsReportedOncePerFileAtItsFirstLine(t *testing.T) {
	files := map[string]string{
		"dom/src/lib.rs": "pub fn f() { infra::a(); }\npub fn g() { infra::a(); }\npub fn h() { infra::c::d(); }",
	}

	result := check(t, labLayers, files, "--package", "dom", "--root", "dom/src/lib.rs", "--crate", "infra=infra/src")

	assert.Equal(t, []string{"dom/src/lib.rs:1", "dom/src/lib.rs:3"}, result.violations)
}

func TestAPlaceAUseAlreadyReportedIsNotReportedAgainByPaths(t *testing.T) {
	files := map[string]string{"dom/src/lib.rs": "use infra::db::Db;\npub fn f() { infra::db::Db::new(); }"}

	result := check(t, labLayers, files, "--package", "dom", "--root", "dom/src/lib.rs", "--crate", "infra=infra/src")

	assert.Equal(t, []string{"dom/src/lib.rs:1"}, result.violations)
}

func TestAnExactPatternWithoutDotsClaimsTheModulesBelowIt(t *testing.T) {
	layers := "layers:\n  domain:\n    - dom/...\n  storage:\n    - flat/storage\nrules:\n  - name: r\n    source: domain\n    deny: [storage]\n"
	files := map[string]string{"dom/src/lib.rs": "pub fn f() { flat::storage::open(); }"}

	result := check(t, layers, files, "--package", "dom", "--root", "dom/src/lib.rs", "--crate", "flat=flat")

	assert.Equal(t, []string{"dom/src/lib.rs:1"}, result.violations)
}

func TestACrateWithoutARootFlagStillUsesItsPackageSourceDirectory(t *testing.T) {
	files := map[string]string{"dom/src/lib.rs": "use crate::x;\npub fn f() { infra::a(); }"}

	result := check(t, labLayers, files, "--package", "dom", "--crate", "infra=infra/src")

	assert.Equal(t, []string{"dom/src/lib.rs:2"}, result.violations)
}

func TestALongLineIsReadInsteadOfFailing(t *testing.T) {
	files := map[string]string{"dom/src/lib.rs": "pub const S: &str = \"" + strings.Repeat("a", 200000) + "\"; use infra::db::Db;\n"}

	result := check(t, labLayers, files, "--package", "dom", "--root", "dom/src/lib.rs", "--crate", "infra=infra/src")

	assert.Equal(t, []string{"dom/src/lib.rs:1"}, result.violations)
	assert.Empty(t, result.failures)
}

func TestAnUnreadableFileIsAToolFailureNotSilence(t *testing.T) {
	files := map[string]string{"dom/src/lib.rs": "pub fn f() {}"}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "arch.yml"), []byte(labLayers), 0o644))
	for name, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	original, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(original) })

	exit := wrapper.Main([]string{"--config", "arch.yml", "--out", "out.sarif", "dom/src/lib.rs", "dom/src/missing.rs"})

	result := readOutcome(t, exit)
	require.Len(t, result.failures, 1)
	assert.Contains(t, result.failures[0], "could not analyze dom/src/missing.rs")
}

func TestUnterminatedSourceDoesNotFail(t *testing.T) {
	files := map[string]string{"dom/src/lib.rs": "pub const S: &str = \"unterminated; use infra::db::Db;\n/* open"}

	result := check(t, labLayers, files, "--package", "dom", "--root", "dom/src/lib.rs", "--crate", "infra=infra/src")

	assert.Equal(t, 0, result.exit)
	assert.Empty(t, result.failures)
	assert.Empty(t, result.violations)
}

const ambiguousLayers = `detect_cycles: true
layers:
  app:
    - app/src/a/...
  left:
    - app/src/shared/...
  right:
    - app/src/shared/...
`

func ambiguousCrate(useSite string) map[string]string {
	return map[string]string{
		"app/src/lib.rs":      "pub mod a; pub mod shared;",
		"app/src/a.rs":        useSite,
		"app/src/shared.rs":   "pub mod x;",
		"app/src/shared/x.rs": "pub fn go() {}",
	}
}

func TestALayerThatCannotBeToldApartIsAFailureNotASilence(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"source":  {"app/src/lib.rs": "pub fn f() {}", "app/src/shared/x.rs": "pub fn go() {}"},
		"use":     ambiguousCrate("use crate::shared::x::go;"),
		"path":    ambiguousCrate("pub fn f() { crate::shared::x::go(); }"),
		"through": ambiguousCrate("use crate::shared as s;\npub fn f() { s::x::go(); }"),
	} {
		layers := ambiguousLayers
		if name == "source" {
			layers = "detect_cycles: true\nlayers:\n  left:\n    - app/src/shared/...\n  right:\n    - app/src/shared/...\n"
		}
		result := check(t, layers, files, "--package", "app")
		assert.NotEmpty(t, result.failures, name)
	}
}
