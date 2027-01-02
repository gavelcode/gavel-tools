package wrapper

import (
	"regexp"
	"slices"
)

const unusedVariableCode = 2034

var unusedVariableName = regexp.MustCompile(`^(\S+) appears unused`)

func dropUnusedVariables(findings []finding) []finding {
	return slices.DeleteFunc(slices.Clone(findings), func(item finding) bool {
		return item.Code == unusedVariableCode
	})
}

func dropUsedElsewhere(findings []finding, files []sourceFile) []finding {
	return slices.DeleteFunc(slices.Clone(findings), func(item finding) bool {
		if item.Code != unusedVariableCode {
			return false
		}
		match := unusedVariableName.FindStringSubmatch(item.Message)
		return match != nil && mentionedElsewhere(match[1], item.File, files)
	})
}

func mentionedElsewhere(name, home string, files []sourceFile) bool {
	mention := regexp.MustCompile(`(?:^|[^A-Za-z0-9_])` + regexp.QuoteMeta(name) + `(\+=|=|[A-Za-z0-9_])?`)
	for _, file := range files {
		if file.path == home {
			continue
		}
		for _, match := range mention.FindAllSubmatch(file.content, -1) {
			if len(match[1]) == 0 {
				return true
			}
		}
	}
	return false
}
