package dddcheck

import (
	"path"
	"slices"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/archtest"
)

const (
	pathSeparator    = "/"
	recursiveSegment = "..."
	wildcardSegment  = "**"
)

type scope struct {
	role   Role
	kernel bool
}

func (config Config) classify(filePath string) (scope, bool) {
	directory := path.Dir(strings.ReplaceAll(filePath, "\\", pathSeparator))
	if matchesAny(directory, config.Kernel) {
		return scope{kernel: true}, true
	}
	rootDepth, inDomain := config.domainRootDepth(directory)
	if !inDomain {
		return scope{}, false
	}
	segments := strings.Split(directory, pathSeparator)
	return scope{role: config.roleOf(segments[min(rootDepth, len(segments)):])}, true
}

func (config Config) domainRootDepth(directory string) (int, bool) {
	depth, matched := 0, false
	for _, pattern := range config.Domain {
		if archtest.MatchLayer(directory, map[string][]string{"domain": {pattern}}) == "" {
			continue
		}
		matched = true
		depth = max(depth, literalPrefixDepth(pattern))
	}
	return depth, matched
}

func literalPrefixDepth(pattern string) int {
	depth := 0
	for _, segment := range strings.Split(pattern, pathSeparator) {
		if segment == wildcardSegment || segment == recursiveSegment || segment == "" {
			break
		}
		depth++
	}
	return depth
}

func (config Config) roleOf(segments []string) Role {
	for index := len(segments) - 1; index >= 0; index-- {
		for _, role := range allRoles() {
			if slices.Contains(config.Roles[role], segments[index]) {
				return role
			}
		}
	}
	return ""
}

func matchesAny(directory string, patterns []string) bool {
	for _, pattern := range patterns {
		if archtest.MatchLayer(directory, map[string][]string{"domain": {pattern}}) != "" {
			return true
		}
	}
	return false
}
