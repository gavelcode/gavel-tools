package archtest

import (
	"cmp"
	"fmt"
	"slices"
)

type LayerDependency struct {
	SourceLayer string
	TargetLayer string
	SourcePkg   string
	TargetPkg   string
	File        string
	Line        int
}

type Analysis struct {
	Violations   []Violation
	Dependencies []LayerDependency
}

func Analyze(sourceFile, sourceLayer string, imports []Import, config Config, modulePrefix string) (Analysis, error) {
	imports = stripModulePrefix(imports, modulePrefix)
	if !config.DetectCycles {
		violations, err := Evaluate(sourceFile, sourceLayer, imports, config.Layers, config.Rules)
		return Analysis{Violations: violations}, err
	}

	var analysis Analysis
	applicableRules := filterRulesForLayer(sourceLayer, config.Rules)
	for _, importEntry := range imports {
		targetLayer, err := config.ResolveLayer(importEntry.Path)
		if err != nil {
			return Analysis{}, fmt.Errorf("resolve layer of import %s at line %d: %w", importEntry.Path, importEntry.Line, err)
		}
		if targetLayer == "" || targetLayer == sourceLayer {
			continue
		}
		analysis.Dependencies = append(analysis.Dependencies, LayerDependency{
			SourceLayer: sourceLayer,
			TargetLayer: targetLayer,
			SourcePkg:   sourcePackage(sourceFile),
			TargetPkg:   importEntry.Path,
			File:        sourceFile,
			Line:        importEntry.Line,
		})
		analysis.Violations = append(analysis.Violations, deniedBy(applicableRules, sourceFile, sourceLayer, targetLayer, importEntry)...)
	}
	return analysis, nil
}

type Report struct {
	trackDependencies bool
	violations        []Violation
	dependencies      []LayerDependency
}

func NewReport(config Config) *Report {
	return &Report{trackDependencies: config.DetectCycles}
}

func (report *Report) Add(analysis Analysis) {
	report.violations = append(report.violations, analysis.Violations...)
	report.dependencies = append(report.dependencies, analysis.Dependencies...)
}

func (report *Report) layerDependencies() []sarifLayerDependency {
	if !report.trackDependencies {
		return nil
	}
	ordered := slices.Clone(report.dependencies)
	slices.SortFunc(ordered, compareDependencies)
	ordered = slices.CompactFunc(ordered, samePackagePair)
	listed := make([]sarifLayerDependency, 0, len(ordered))
	for _, dependency := range ordered {
		listed = append(listed, sarifLayerDependency(dependency))
	}
	return listed
}

func compareDependencies(first, second LayerDependency) int {
	return cmp.Or(
		cmp.Compare(first.SourceLayer, second.SourceLayer),
		cmp.Compare(first.TargetLayer, second.TargetLayer),
		cmp.Compare(first.SourcePkg, second.SourcePkg),
		cmp.Compare(first.TargetPkg, second.TargetPkg),
		cmp.Compare(first.File, second.File),
		cmp.Compare(first.Line, second.Line),
	)
}

func samePackagePair(first, second LayerDependency) bool {
	return first.SourceLayer == second.SourceLayer && first.TargetLayer == second.TargetLayer &&
		first.SourcePkg == second.SourcePkg && first.TargetPkg == second.TargetPkg
}
