package nocomments

func sqlComments(source []rune) []int {
	var found []int
	cursor := 0
	for cursor < len(source) {
		symbol := source[cursor]
		switch {
		case hasAt(source, cursor, "--"):
			found = append(found, cursor)
			cursor = endOfLine(source, cursor)
		case hasAt(source, cursor, "/*"):
			found = append(found, cursor)
			cursor = endOfBlockComment(source, cursor, true)
		case symbol == '\'' || symbol == '"':
			cursor = endOfDoubledQuote(source, cursor)
		case symbol == '$':
			cursor = endOfDollarQuote(source, cursor)
		default:
			cursor++
		}
	}
	return found
}

func endOfDoubledQuote(source []rune, origin int) int {
	quote := source[origin]
	for cursor := origin + 1; cursor < len(source); {
		switch {
		case source[cursor] != quote:
			cursor++
		case runeAt(source, cursor+1) == quote:
			cursor += 2
		default:
			return cursor + 1
		}
	}
	return len(source)
}

func endOfDollarQuote(source []rune, origin int) int {
	tagLength := 0
	for origin+1+tagLength < len(source) && isWord(source[origin+1+tagLength]) {
		tagLength++
	}
	if runeAt(source, origin+1+tagLength) != '$' {
		return origin + 1
	}
	tag := string(source[origin : origin+tagLength+2])
	closing := indexOf(source, origin+len([]rune(tag)), tag)
	if closing >= len(source) {
		return len(source)
	}
	return closing + len([]rune(tag))
}
