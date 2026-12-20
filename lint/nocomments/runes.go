package nocomments

import "unicode"

func hasAt(source []rune, cursor int, pattern string) bool {
	if cursor < 0 {
		return false
	}
	for offset, want := range []rune(pattern) {
		if cursor+offset >= len(source) || source[cursor+offset] != want {
			return false
		}
	}
	return true
}

func runeAt(source []rune, cursor int) rune {
	if cursor < 0 || cursor >= len(source) {
		return 0
	}
	return source[cursor]
}

func endOfLine(source []rune, origin int) int {
	for cursor := origin; cursor < len(source); cursor++ {
		if source[cursor] == '\n' {
			return cursor
		}
	}
	return len(source)
}

func indexOf(source []rune, origin int, pattern string) int {
	for cursor := origin; cursor < len(source); cursor++ {
		if hasAt(source, cursor, pattern) {
			return cursor
		}
	}
	return len(source)
}

func isWord(symbol rune) bool {
	return symbol == '_' || unicode.IsLetter(symbol) || unicode.IsDigit(symbol)
}

func endOfBlockComment(source []rune, origin int, nested bool) int {
	depth := 0
	cursor := origin
	if !nested {
		cursor += 2
	}
	for cursor < len(source) {
		switch {
		case nested && hasAt(source, cursor, "/*"):
			depth++
			cursor += 2
		case hasAt(source, cursor, "*/"):
			depth--
			cursor += 2
			if depth <= 0 || !nested {
				return cursor
			}
		default:
			cursor++
		}
	}
	return len(source)
}

func isSpace(symbol rune) bool {
	return unicode.IsSpace(symbol)
}

const (
	tripleQuoteLength     = 3
	htmlCommentOpenLength = 4
)
