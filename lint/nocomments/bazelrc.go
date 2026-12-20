package nocomments

func bazelrcComments(source []rune) []int {
	var found []int
	var quote rune
	cursor := 0
	for cursor < len(source) {
		symbol := source[cursor]
		if quote != 0 {
			if symbol == quote || symbol == '\n' {
				quote = 0
			}
			cursor++
			continue
		}
		if symbol == '#' && startsAfterSpace(source, cursor) {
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

func startsAfterSpace(source []rune, cursor int) bool {
	return cursor == 0 || isSpace(source[cursor-1])
}
