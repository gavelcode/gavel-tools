package wrapper

import (
	"path"
	"path/filepath"
	"slices"

	"github.com/gavelcode/gavel-tools/lint/archtest"
	"github.com/gavelcode/gavel-tools/lint/lang/rust/resolve"
)

func evaluateFile(sourceFile string, crate *resolve.Crate, config archtest.Config) (archtest.Analysis, error) {
	layer, err := placeOf(config, crate.Location(sourceFile), path.Dir(filepath.ToSlash(sourceFile)))
	if err != nil {
		return archtest.Analysis{}, err
	}
	if layer.name == "" {
		return archtest.Analysis{}, nil
	}

	imports, err := importsOf(crate.References(sourceFile), config)
	if err != nil {
		return archtest.Analysis{}, err
	}
	return archtest.Analyze(sourceFile, layer.name, imports, config, "")
}

type place struct {
	path string
	name string
}

func placeOf(config archtest.Config, location, fallback string) (place, error) {
	layerName, err := config.ResolveLayer(location)
	if err != nil || layerName != "" {
		return place{path: location, name: layerName}, err
	}
	layerName, err = config.ResolveLayer(fallback)
	if err != nil || layerName == "" {
		return place{path: location}, err
	}
	return place{path: fallback, name: layerName}, nil
}

func targetOf(config archtest.Config, location string) (place, error) {
	return placeOf(config, location, path.Dir(location))
}

func importsOf(references []resolve.Reference, config archtest.Config) ([]archtest.Import, error) {
	var imports []archtest.Import
	declared := map[string]bool{}
	for _, reference := range references {
		if !reference.Declaration {
			continue
		}
		target, err := targetOf(config, reference.Location)
		if err != nil {
			return nil, err
		}
		declared[target.path] = true
		imports = append(imports, archtest.Import{Path: target.path, Line: reference.Line})
	}
	mentioned, err := mentionedImports(references, declared, config)
	if err != nil {
		return nil, err
	}
	return dedupeImports(append(imports, mentioned...)), nil
}

func mentionedImports(references []resolve.Reference, declared map[string]bool, config archtest.Config) ([]archtest.Import, error) {
	firstLine := map[string]int{}
	var order []string
	for _, reference := range references {
		if reference.Declaration {
			continue
		}
		target, err := targetOf(config, reference.Location)
		if err != nil {
			return nil, err
		}
		reported, err := alreadyCovered(config, reference, target, declared)
		if err != nil {
			return nil, err
		}
		if reported {
			continue
		}
		if line, seen := firstLine[target.path]; !seen {
			order = append(order, target.path)
		} else if line <= reference.Line {
			continue
		}
		firstLine[target.path] = reference.Line
	}
	imports := make([]archtest.Import, 0, len(order))
	for _, location := range order {
		imports = append(imports, archtest.Import{Path: location, Line: firstLine[location]})
	}
	slices.SortStableFunc(imports, func(first, second archtest.Import) int { return first.Line - second.Line })
	return imports, nil
}

func alreadyCovered(config archtest.Config, reference resolve.Reference, target place, declared map[string]bool) (bool, error) {
	if declared[target.path] {
		return true, nil
	}
	if reference.Through == "" {
		return false, nil
	}
	through, err := targetOf(config, reference.Through)
	if err != nil {
		return false, err
	}
	return through.name == target.name, nil
}

func dedupeImports(imports []archtest.Import) []archtest.Import {
	alreadySeen := make(map[archtest.Import]bool, len(imports))
	unique := make([]archtest.Import, 0, len(imports))
	for _, imp := range imports {
		if alreadySeen[imp] {
			continue
		}
		alreadySeen[imp] = true
		unique = append(unique, imp)
	}
	return unique
}
