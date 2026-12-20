package nocomments

func cssComments(source []rune) []int {
	var found []int
	cursor := 0
	for cursor < len(source) {
		symbol := source[cursor]
		switch {
		case hasAt(source, cursor, "/*"):
			found = append(found, cursor)
			cursor = indexOf(source, cursor+2, "*/") + 2
		case symbol == '"' || symbol == '\'':
			cursor = endOfCSSString(source, cursor)
		default:
			cursor++
		}
	}
	return found
}

func endOfCSSString(source []rune, origin int) int {
	quote := source[origin]
	cursor := origin + 1
	for cursor < len(source) && source[cursor] != quote && source[cursor] != '\n' {
		if source[cursor] == '\\' {
			cursor += 2
		} else {
			cursor++
		}
	}
	return cursor + 1
}
