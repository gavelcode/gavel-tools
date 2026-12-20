package nocomments

func pythonComments(source []rune) []int {
	var found []int
	cursor := 0
	if hasAt(source, 0, "#!") {
		cursor = endOfLine(source, 0)
	}
	for cursor < len(source) {
		switch source[cursor] {
		case '#':
			found = append(found, cursor)
			cursor = endOfLine(source, cursor)
		case '"', '\'':
			cursor = endOfPythonString(source, cursor)
		default:
			cursor++
		}
	}
	return found
}

func endOfPythonString(source []rune, origin int) int {
	if hasFStringPrefix(source, origin) {
		return endOfFString(source, origin)
	}
	return endOfTripleQuotable(source, origin)
}

func hasFStringPrefix(source []rune, origin int) bool {
	for back := 1; back <= 2; back++ {
		switch runeAt(source, origin-back) {
		case 'f', 'F':
			return true
		case 'r', 'R', 'b', 'B', 'u', 'U':
		default:
			return false
		}
	}
	return false
}

func endOfFString(source []rune, origin int) int {
	quote := source[origin]
	triple := runeAt(source, origin+1) == quote && runeAt(source, origin+2) == quote
	closing := string(quote)
	cursor := origin + 1
	if triple {
		closing = string([]rune{quote, quote, quote})
		cursor = origin + tripleQuoteLength
	}
	for cursor < len(source) {
		switch {
		case skipsTwo(source, cursor):
			cursor += 2
		case source[cursor] == '{':
			cursor = endOfReplacementField(source, cursor+1)
		case hasAt(source, cursor, closing):
			return cursor + len(closing)
		case source[cursor] == '\n' && !triple:
			return cursor
		default:
			cursor++
		}
	}
	return len(source)
}

func endOfReplacementField(source []rune, origin int) int {
	depth := 1
	for cursor := origin; cursor < len(source); {
		switch source[cursor] {
		case '{':
			depth++
			cursor++
		case '}':
			depth--
			cursor++
			if depth == 0 {
				return cursor
			}
		case '"', '\'':
			cursor = endOfPythonString(source, cursor)
		default:
			cursor++
		}
	}
	return len(source)
}

func skipsTwo(source []rune, cursor int) bool {
	return source[cursor] == '\\' || hasAt(source, cursor, "{{") || hasAt(source, cursor, "}}")
}
