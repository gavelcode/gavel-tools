package nocomments

func shellComments(source []rune) []int {
	var found []int
	var quote rune
	cursor := 0
	if hasAt(source, 0, "#!") {
		cursor = endOfLine(source, 0)
	}
	for cursor < len(source) {
		symbol := source[cursor]
		if quote != 0 {
			cursor += shellQuotedStep(quote, symbol)
			if symbol == quote {
				quote = 0
			}
			continue
		}
		if symbol == '\\' {
			cursor += 2
			continue
		}
		if symbol == '#' && startsWord(source, cursor) {
			found = append(found, cursor)
			cursor = endOfLine(source, cursor)
			continue
		}
		if symbol == '"' || symbol == '\'' {
			quote = symbol
		}
		cursor++
	}
	return found
}

func shellQuotedStep(quote, symbol rune) int {
	if quote == '"' && symbol == '\\' {
		return 2
	}
	return 1
}

func startsWord(source []rune, cursor int) bool {
	return cursor == 0 || isSpace(source[cursor-1]) || source[cursor-1] == ';'
}
