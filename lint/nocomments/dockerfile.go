package nocomments

import (
	"regexp"
	"strings"
)

var parserDirective = regexp.MustCompile(`^#\s*(syntax|escape|check)\s*=`)

func dockerfileComments(source []rune) []int {
	var found []int
	inDirectives := true
	start := 0
	for start <= len(source) {
		finish := endOfLine(source, start)
		text := strings.TrimSpace(string(source[start:finish]))
		directive := parserDirective.MatchString(text)
		if !directive {
			inDirectives = false
		}
		if strings.HasPrefix(text, "#") && (!inDirectives || !directive) {
			found = append(found, start+leadingSpaces(source[start:finish]))
		}
		start = finish + 1
	}
	return found
}

func leadingSpaces(line []rune) int {
	count := 0
	for count < len(line) && isSpace(line[count]) {
		count++
	}
	return count
}
