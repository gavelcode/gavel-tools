package nocomments_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/nocomments"
)

func TestClassifyChecksAuthoredSourcesByExtension(t *testing.T) {
	tests := map[string]nocomments.Syntax{
		"core/a/src/lib.rs":         nocomments.SyntaxRust,
		"apps/web/src/App.tsx":      nocomments.SyntaxScript,
		"a/b.ts":                    nocomments.SyntaxScript,
		"a/b.js":                    nocomments.SyntaxScript,
		"a/b.jsx":                   nocomments.SyntaxScript,
		"a/b.mjs":                   nocomments.SyntaxScript,
		"a/b.cjs":                   nocomments.SyntaxScript,
		"a/b.css":                   nocomments.SyntaxCSS,
		"a/b.json":                  nocomments.SyntaxJSON,
		"a/b.toml":                  nocomments.SyntaxTOML,
		"a/b.bazelrc":               nocomments.SyntaxBazelrc,
		"openapi/v1/openapi.yaml":   nocomments.SyntaxYAML,
		"a/b.yml":                   nocomments.SyntaxYAML,
		"core/a/BUILD.bazel":        nocomments.SyntaxStarlark,
		"MODULE.bazel":              nocomments.SyntaxStarlark,
		"lint/aspects/defs.bzl":     nocomments.SyntaxStarlark,
		"a/0001_x.sql":              nocomments.SyntaxSQL,
		"deploy/local/server.plist": nocomments.SyntaxHTML,
		"a/index.html":              nocomments.SyntaxHTML,
		"deploy/local/install.sh":   nocomments.SyntaxShell,
		"cmd/main.go":               nocomments.SyntaxGo,
		"a/B.java":                  nocomments.SyntaxJava,
		"a/B.kt":                    nocomments.SyntaxKotlin,
		"build.gradle.kts":          nocomments.SyntaxKotlin,
		"a/b.py":                    nocomments.SyntaxPython,
		"a/b.pyi":                   nocomments.SyntaxPython,
		"go.mod":                    nocomments.SyntaxGoMod,
		"sub/go.work":               nocomments.SyntaxGoMod,
		"Dockerfile":                nocomments.SyntaxDockerfile,
		"images/Dockerfile":         nocomments.SyntaxDockerfile,
		"images/Dockerfile.dev":     nocomments.SyntaxDockerfile,
		"images/app.dockerfile":     nocomments.SyntaxDockerfile,
		".bazelrc":                  nocomments.SyntaxBazelrc,
		".gavel/gavel.bazelrc":      nocomments.SyntaxBazelrc,
		".gitignore":                nocomments.SyntaxGitignore,
		"apps/web/.prettierignore":  nocomments.SyntaxGitignore,
		"BUILD":                     nocomments.SyntaxStarlark,
		"WORKSPACE":                 nocomments.SyntaxStarlark,
	}
	for path, syntax := range tests {
		assert.Equal(t, nocomments.Checked(syntax), nocomments.Classify(path), path)
	}
}

func TestClassifyExemptsLockFilesAndGeneratedManifestsByName(t *testing.T) {
	paths := []string{
		"Cargo.lock",
		"MODULE.bazel.lock",
		"deep/dir/yarn.lock",
		"poetry.lock",
		"apps/web/pnpm-lock.yaml",
		"package-lock.json",
		"a/npm-shrinkwrap-lock.json",
		"go.sum",
		"sub/go.sum",
		"go.work.sum",
	}
	for _, path := range paths {
		assert.Equal(t, nocomments.Exempt(), nocomments.Classify(path), path)
	}
}

func TestClassifyExemptsDocumentationVersionPinsAndFonts(t *testing.T) {
	for _, path := range []string{"CLAUDE.md", ".bazelversion", "a/b.ttf", "a/b.woff2"} {
		assert.Equal(t, nocomments.Exempt(), nocomments.Classify(path), path)
	}
}

func TestClassifyLeavesUndecidedFileTypesUnknown(t *testing.T) {
	for _, path := range []string{"assets/logo.png", "Makefile", "a/b.txt", "LICENSE"} {
		assert.Equal(t, nocomments.Unknown(), nocomments.Classify(path), path)
	}
}
