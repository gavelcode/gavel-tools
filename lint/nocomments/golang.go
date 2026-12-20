package nocomments

import "strings"

type goComment struct {
	start  int
	finish int
	block  bool
}

func goComments(source []rune) []int {
	comments := goCommentRanges(source)
	var found []int
	for index, comment := range comments {
		if goExempt(source, comments, index) {
			continue
		}
		found = append(found, comment.start)
	}
	return found
}

func goCommentRanges(source []rune) []goComment {
	var comments []goComment
	cursor := 0
	for cursor < len(source) {
		switch {
		case hasAt(source, cursor, "//"):
			finish := endOfLine(source, cursor)
			comments = append(comments, goComment{start: cursor, finish: finish})
			cursor = finish
		case hasAt(source, cursor, "/*"):
			finish := endOfBlockComment(source, cursor, false)
			comments = append(comments, goComment{start: cursor, finish: finish, block: true})
			cursor = finish
		case source[cursor] == '"':
			cursor = endOfGoString(source, cursor)
		case source[cursor] == '`':
			cursor = skipPast(source, cursor+1, "`")
		case source[cursor] == '\'':
			cursor = endOfRuneLiteral(source, cursor)
		default:
			cursor++
		}
	}
	return comments
}

func endOfGoString(source []rune, origin int) int {
	for cursor := origin + 1; cursor < len(source); {
		switch source[cursor] {
		case '\\':
			cursor += 2
		case '"':
			return cursor + 1
		case '\n':
			return cursor
		default:
			cursor++
		}
	}
	return len(source)
}

func endOfRuneLiteral(source []rune, origin int) int {
	cursor := origin + 1
	if runeAt(source, cursor) == '\\' {
		cursor++
	}
	cursor++
	for cursor < len(source) && source[cursor] != '\'' && source[cursor] != '\n' {
		cursor++
	}
	return min(cursor+1, len(source))
}

func goExempt(source []rune, comments []goComment, index int) bool {
	comment := comments[index]
	if !comment.block && isGoDirective(string(source[comment.start:comment.finish])) {
		return true
	}
	return precedesImportC(source, comments, index)
}

func isGoDirective(text string) bool {
	directiveBody := strings.TrimPrefix(text, "//")
	for _, prefix := range []string{"go:", "line ", "export "} {
		if strings.HasPrefix(directiveBody, prefix) {
			return true
		}
	}
	return strings.HasPrefix(strings.TrimLeft(directiveBody, " \t"), "+build")
}

func precedesImportC(source []rune, comments []goComment, index int) bool {
	final := index
	for final+1 < len(comments) && adjacent(source, comments[final], comments[final+1]) {
		final++
	}
	following := comments[final].finish + 1
	if comments[final].block {
		following = comments[final].finish
		if runeAt(source, following) == '\n' {
			following++
		}
	}
	return hasAt(source, following, "import \"C\"")
}

func adjacent(source []rune, first, second goComment) bool {
	if first.block || second.block {
		return false
	}
	return second.start == first.finish+1 || isIndentOnly(source, first.finish+1, second.start)
}

func isIndentOnly(source []rune, origin, to int) bool {
	if to < origin {
		return false
	}
	for cursor := origin; cursor < to; cursor++ {
		if source[cursor] != ' ' && source[cursor] != '\t' {
			return false
		}
	}
	return true
}
