package archtest

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const (
	recursiveSuffix = "..."
	wildcardSegment = "**"
	pathSeparator   = "/"
)

var ErrAmbiguousLayer = errors.New("ambiguous layer")

type LayerClaim struct {
	Layer    string
	Patterns []string
}

type AmbiguousLayerError struct {
	Path   string
	Claims []LayerClaim
}

func (ambiguous *AmbiguousLayerError) Error() string {
	return fmt.Sprintf("%s: path %q is claimed equally by layers %s: one of the patterns must be more specific",
		ErrAmbiguousLayer.Error(), ambiguous.Path, ambiguous.DescribeClaims())
}

func (ambiguous *AmbiguousLayerError) DescribeClaims() string {
	described := make([]string, 0, len(ambiguous.Claims))
	for _, claim := range ambiguous.Claims {
		described = append(described, claim.Layer+" ("+strings.Join(claim.Patterns, ", ")+")")
	}
	return joinNames(described)
}

func (ambiguous *AmbiguousLayerError) Unwrap() error {
	return ErrAmbiguousLayer
}

func joinNames(names []string) string {
	if len(names) < minimumToJoinWithAnd {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

const minimumToJoinWithAnd = 2

func Matches(path string, patterns []string) bool {
	return bestMatchSpecificity(path, patterns) >= 0
}

func (config Config) ResolveLayer(target string) (string, error) {
	return resolveLayer(target, config.Layers, config.Rules, config.DetectCycles)
}

func ResolveLayer(target string, layers map[string][]string, rules []Rule) (string, error) {
	return resolveLayer(target, layers, rules, false)
}

func resolveLayer(target string, layers map[string][]string, rules []Rule, everyLayerCounts bool) (string, error) {
	claims := strongestClaims(target, layers)
	switch {
	case len(claims) == 0:
		return "", nil
	case len(claims) == 1 || (!everyLayerCounts && !anyRuleTouches(claims, rules)):
		return claims[0].Layer, nil
	}
	return "", &AmbiguousLayerError{Path: target, Claims: claims}
}

func strongestClaims(target string, layers map[string][]string) []LayerClaim {
	var claims []LayerClaim
	strongest := -1
	for _, layerName := range slices.Sorted(maps.Keys(layers)) {
		patterns := layers[layerName]
		level := bestMatchSpecificity(target, patterns)
		if level < 0 || level < strongest {
			continue
		}
		if level > strongest {
			strongest, claims = level, nil
		}
		claims = append(claims, LayerClaim{Layer: layerName, Patterns: matchingAt(target, patterns, level)})
	}
	return claims
}

func matchingAt(path string, patterns []string, level int) []string {
	var matching []string
	for _, pattern := range patterns {
		if matchPattern(path, pattern) && specificity(pattern) == level {
			matching = append(matching, pattern)
		}
	}
	slices.Sort(matching)
	return slices.Compact(matching)
}

func anyRuleTouches(claims []LayerClaim, rules []Rule) bool {
	for _, claim := range claims {
		for _, candidate := range rules {
			if candidate.Source == claim.Layer || slices.Contains(candidate.Deny, claim.Layer) {
				return true
			}
		}
	}
	return false
}

func bestMatchSpecificity(path string, patterns []string) int {
	highestSpecificity := -1
	for _, pattern := range patterns {
		if matchPattern(path, pattern) {
			highestSpecificity = max(highestSpecificity, specificity(pattern))
		}
	}
	return highestSpecificity
}

func specificity(pattern string) int {
	count := 0
	for _, segment := range strings.Split(pattern, pathSeparator) {
		if segment != "" && segment != wildcardSegment && segment != recursiveSuffix {
			count++
		}
	}
	return count
}

func matchPattern(path, pattern string) bool {
	if strings.Contains(pattern, wildcardSegment) {
		return matchWildcard(path, pattern)
	}

	return matchSimple(path, pattern)
}

func matchSimple(importPath, pattern string) bool {
	if !strings.HasSuffix(pattern, recursiveSuffix) {
		return importPath == pattern
	}

	prefix := strings.TrimSuffix(pattern, recursiveSuffix)
	prefix = strings.TrimSuffix(prefix, pathSeparator)

	return importPath == prefix || strings.HasPrefix(importPath, prefix+pathSeparator)
}

func matchWildcard(path, pattern string) bool {
	patternParts := strings.Split(pattern, pathSeparator)
	pathParts := strings.Split(path, pathSeparator)

	return matchParts(pathParts, patternParts, 0, 0)
}

func matchParts(pathParts, patternParts []string, patternIdx, pathIdx int) bool {
	for patternIdx < len(patternParts) && pathIdx < len(pathParts) {
		patternSegment := patternParts[patternIdx]

		if patternSegment == wildcardSegment {
			return matchDoubleWildcard(pathParts, patternParts, patternIdx, pathIdx)
		}

		if patternSegment == recursiveSuffix {
			return true
		}

		if patternSegment != pathParts[pathIdx] {
			return false
		}

		patternIdx++
		pathIdx++
	}

	if patternIdx < len(patternParts) && patternParts[patternIdx] == recursiveSuffix {
		return true
	}

	return patternIdx == len(patternParts) && pathIdx == len(pathParts)
}

func matchDoubleWildcard(pathParts, patternParts []string, patternIdx, pathIdx int) bool {
	remaining := patternParts[patternIdx+1:]
	for start := pathIdx; start < len(pathParts); start++ {
		if matchParts(pathParts, remaining, 0, start) {
			return true
		}
	}
	return false
}
