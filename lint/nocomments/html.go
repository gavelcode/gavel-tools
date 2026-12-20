package nocomments

import "strings"

func htmlComments(source []rune) []int {
	var found []int
	cursor := 0
	for cursor < len(source) {
		switch {
		case hasAt(source, cursor, "<!--"):
			found = append(found, cursor)
			cursor = skipPast(source, cursor+htmlCommentOpenLength, "-->")
		case source[cursor] == '<':
			var inner []int
			cursor, inner = scanTag(source, cursor)
			found = append(found, inner...)
		default:
			cursor++
		}
	}
	return found
}

func skipPast(source []rune, origin int, pattern string) int {
	finish := indexOf(source, origin, pattern)
	if finish >= len(source) {
		return len(source)
	}
	return finish + len([]rune(pattern))
}

func scanTag(source []rune, origin int) (int, []int) {
	nameEnd := origin + 1
	for nameEnd < len(source) && (isWord(source[nameEnd]) && source[nameEnd] != '_') {
		nameEnd++
	}
	tagName := strings.ToLower(string(source[origin+1 : nameEnd]))
	cursor := endOfTagHead(source, origin+1)
	bodyStart := min(cursor+1, len(source))
	selfClosed := cursor > 0 && runeAt(source, cursor-1) == '/'
	if selfClosed || (tagName != "script" && tagName != "style") {
		return bodyStart, nil
	}
	bodyEnd := indexOf(source, bodyStart, "</"+tagName)
	walker := cssComments
	if tagName == "script" {
		walker = scriptComments
	}
	var found []int
	for _, offset := range walker(source[bodyStart:bodyEnd]) {
		found = append(found, bodyStart+offset)
	}
	return bodyEnd, found
}

func endOfTagHead(source []rune, origin int) int {
	var quote rune
	cursor := origin
	for cursor < len(source) {
		symbol := source[cursor]
		switch {
		case quote == 0 && symbol == '>':
			return cursor
		case quote == 0 && (symbol == '"' || symbol == '\''):
			quote = symbol
		case quote != 0 && symbol == quote:
			quote = 0
		}
		cursor++
	}
	return cursor
}
