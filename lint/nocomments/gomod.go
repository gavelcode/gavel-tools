package nocomments

import "strings"

func goModComments(source []rune) []int {
	var found []int
	cursor := 0
	for cursor < len(source) {
		switch {
		case hasAt(source, cursor, "//"):
			if !isIndirectMarker(source, cursor) {
				found = append(found, cursor)
			}
			cursor = endOfLine(source, cursor)
		case source[cursor] == '"':
			cursor = endOfGoString(source, cursor)
		case source[cursor] == '`':
			cursor = skipPast(source, cursor+1, "`")
		default:
			cursor++
		}
	}
	return found
}

func isIndirectMarker(source []rune, cursor int) bool {
	lineEnd := endOfLine(source, cursor)
	if string(source[cursor:lineEnd]) != "// indirect" {
		return false
	}
	lineStart := cursor
	for lineStart > 0 && source[lineStart-1] != '\n' {
		lineStart--
	}
	return strings.TrimSpace(string(source[lineStart:cursor])) != ""
}
