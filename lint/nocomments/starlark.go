package nocomments

func starlarkComments(source []rune) []int {
	return hashCommentsWithTripleQuotes(source)
}

func hashCommentsWithTripleQuotes(source []rune) []int {
	var found []int
	cursor := 0
	for cursor < len(source) {
		switch source[cursor] {
		case '#':
			found = append(found, cursor)
			cursor = endOfLine(source, cursor)
		case '"', '\'':
			cursor = endOfTripleQuotable(source, cursor)
		default:
			cursor++
		}
	}
	return found
}

func endOfTripleQuotable(source []rune, origin int) int {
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
		case source[cursor] == '\\':
			cursor += 2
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
