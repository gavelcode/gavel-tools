package nocomments

func gitignoreComments(source []rune) []int {
	var found []int
	for cursor, symbol := range source {
		if symbol == '#' && (cursor == 0 || source[cursor-1] == '\n') {
			found = append(found, cursor)
		}
	}
	return found
}
