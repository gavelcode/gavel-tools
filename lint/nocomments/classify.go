package nocomments

import (
	"path"
	"strings"
)

type Kind int

const (
	KindChecked Kind = iota
	KindExempt
	KindUnknown
)

type Classification struct {
	Kind   Kind
	Syntax Syntax
}

func Checked(syntax Syntax) Classification {
	return Classification{Kind: KindChecked, Syntax: syntax}
}

func Exempt() Classification {
	return Classification{Kind: KindExempt}
}

func Unknown() Classification {
	return Classification{Kind: KindUnknown}
}

var exemptSuffixes = []string{".lock", "-lock.yaml", "-lock.json"}

var exemptNames = map[string]bool{
	"go.sum":      true,
	"go.work.sum": true,
}

var byName = map[string]Classification{
	".bazelrc":        Checked(SyntaxBazelrc),
	".gitignore":      Checked(SyntaxGitignore),
	".prettierignore": Checked(SyntaxGitignore),
	".bazelversion":   Exempt(),
	"BUILD":           Checked(SyntaxStarlark),
	"WORKSPACE":       Checked(SyntaxStarlark),
	"go.mod":          Checked(SyntaxGoMod),
	"go.work":         Checked(SyntaxGoMod),
	"Dockerfile":      Checked(SyntaxDockerfile),
}

var byExtension = map[string]Classification{
	"rs":         Checked(SyntaxRust),
	"ts":         Checked(SyntaxScript),
	"tsx":        Checked(SyntaxScript),
	"js":         Checked(SyntaxScript),
	"jsx":        Checked(SyntaxScript),
	"mjs":        Checked(SyntaxScript),
	"cjs":        Checked(SyntaxScript),
	"css":        Checked(SyntaxCSS),
	"json":       Checked(SyntaxJSON),
	"toml":       Checked(SyntaxTOML),
	"bazelrc":    Checked(SyntaxBazelrc),
	"yaml":       Checked(SyntaxYAML),
	"yml":        Checked(SyntaxYAML),
	"bazel":      Checked(SyntaxStarlark),
	"bzl":        Checked(SyntaxStarlark),
	"sql":        Checked(SyntaxSQL),
	"html":       Checked(SyntaxHTML),
	"plist":      Checked(SyntaxHTML),
	"sh":         Checked(SyntaxShell),
	"go":         Checked(SyntaxGo),
	"java":       Checked(SyntaxJava),
	"kt":         Checked(SyntaxKotlin),
	"kts":        Checked(SyntaxKotlin),
	"py":         Checked(SyntaxPython),
	"pyi":        Checked(SyntaxPython),
	"dockerfile": Checked(SyntaxDockerfile),
	"md":         Exempt(),
	"ttf":        Exempt(),
	"woff2":      Exempt(),
}

func Classify(filePath string) Classification {
	fileName := path.Base(filePath)
	if isNotAuthored(fileName) {
		return Exempt()
	}
	if classification, known := byName[fileName]; known {
		return classification
	}
	if strings.HasPrefix(fileName, "Dockerfile.") {
		return Checked(SyntaxDockerfile)
	}
	dot := strings.LastIndex(fileName, ".")
	if dot < 0 {
		return Unknown()
	}
	if classification, known := byExtension[fileName[dot+1:]]; known {
		return classification
	}
	return Unknown()
}

func isNotAuthored(fileName string) bool {
	if exemptNames[fileName] {
		return true
	}
	for _, suffix := range exemptSuffixes {
		if strings.HasSuffix(fileName, suffix) {
			return true
		}
	}
	return false
}
