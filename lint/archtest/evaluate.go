package archtest

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

const generatedPathParts = 4

type Import struct {
	Path string
	Line int
}

type Violation struct {
	RuleName    string
	SourceFile  string
	SourceLine  int
	SourcePkg   string
	TargetPkg   string
	SourceLayer string
	TargetLayer string
	Message     string
}

func EvaluateWithModule(sourceFile, sourceLayer string, imports []Import, layers map[string][]string, rules []Rule, modulePrefix string) ([]Violation, error) {
	return Evaluate(sourceFile, sourceLayer, stripModulePrefix(imports, modulePrefix), layers, rules)
}

func stripModulePrefix(imports []Import, modulePrefix string) []Import {
	if modulePrefix == "" {
		return imports
	}
	stripped := make([]Import, 0, len(imports))
	prefix := modulePrefix + "/"
	for _, importEntry := range imports {
		if strings.HasPrefix(importEntry.Path, prefix) {
			stripped = append(stripped, Import{Path: strings.TrimPrefix(importEntry.Path, prefix), Line: importEntry.Line})
		} else {
			stripped = append(stripped, importEntry)
		}
	}
	return stripped
}

func Evaluate(sourceFile, sourceLayer string, imports []Import, layers map[string][]string, rules []Rule) ([]Violation, error) {
	applicableRules := filterRulesForLayer(sourceLayer, rules)
	if len(applicableRules) == 0 {
		return nil, nil
	}

	var violations []Violation
	for _, importEntry := range imports {
		targetLayer, err := ResolveLayer(importEntry.Path, layers, rules)
		if err != nil {
			return nil, fmt.Errorf("resolve layer of import %s at line %d: %w", importEntry.Path, importEntry.Line, err)
		}
		if targetLayer == "" || targetLayer == sourceLayer {
			continue
		}

		violations = append(violations, deniedBy(applicableRules, sourceFile, sourceLayer, targetLayer, importEntry)...)
	}

	return violations, nil
}

func deniedBy(applicableRules []Rule, sourceFile, sourceLayer, targetLayer string, importEntry Import) []Violation {
	var violations []Violation
	for _, archRule := range applicableRules {
		if isDenied(targetLayer, archRule.Deny) {
			violations = append(violations, Violation{
				RuleName:    archRule.Name,
				SourceFile:  sourceFile,
				SourceLine:  importEntry.Line,
				SourcePkg:   sourcePackage(sourceFile),
				TargetPkg:   importEntry.Path,
				SourceLayer: sourceLayer,
				TargetLayer: targetLayer,
				Message:     fmt.Sprintf("%s imports %s (layer %q -> %q denied by rule %q)", sourceFile, importEntry.Path, sourceLayer, targetLayer, archRule.Name),
			})
		}
	}
	return violations
}

func sourcePackage(sourceFile string) string {
	slashed := filepath.ToSlash(sourceFile)
	if parts := strings.SplitN(slashed, "/", generatedPathParts); len(parts) == generatedPathParts && parts[0] == "bazel-out" && parts[2] == "bin" {
		slashed = parts[generatedPathParts-1]
	}
	return path.Dir(slashed)
}

func filterRulesForLayer(layer string, rules []Rule) []Rule {
	var matched []Rule
	for _, r := range rules {
		if r.Source == layer {
			matched = append(matched, r)
		}
	}
	return matched
}

func isDenied(targetLayer string, denyList []string) bool {
	for _, denied := range denyList {
		if denied == targetLayer {
			return true
		}
	}
	return false
}
