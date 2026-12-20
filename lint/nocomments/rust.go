package nocomments

import "unicode"

func rustComments(source []rune) []int {
	var found []int
	cursor := 0
	for cursor < len(source) {
		symbol := source[cursor]
		switch {
		case hasAt(source, cursor, "//"):
			found = append(found, cursor)
			cursor = endOfLine(source, cursor)
		case hasAt(source, cursor, "/*"):
			found = append(found, cursor)
			cursor = endOfBlockComment(source, cursor, true)
		case symbol == '"':
			cursor = endOfEscapedString(source, cursor+1)
		case symbol == '\'':
			cursor = endOfQuoteOrLifetime(source, cursor)
		case isWord(symbol) && !unicode.IsDigit(symbol):
			cursor = endOfIdentifierOrPrefixedLiteral(source, cursor)
		default:
			cursor++
		}
	}
	return found
}

func endOfEscapedString(source []rune, origin int) int {
	for cursor := origin; cursor < len(source); {
		switch source[cursor] {
		case '\\':
			cursor += 2
		case '"':
			return cursor + 1
		default:
			cursor++
		}
	}
	return len(source)
}

func endOfRawString(source []rune, origin, hashes int) int {
	for cursor := origin; cursor < len(source); cursor++ {
		if source[cursor] == '"' && hasAt(source, cursor+1, repeat('#', hashes)) {
			return cursor + 1 + hashes
		}
	}
	return len(source)
}

func repeat(symbol rune, count int) string {
	text := make([]rune, count)
	for index := range text {
		text[index] = symbol
	}
	return string(text)
}

func endOfQuoteOrLifetime(source []rune, origin int) int {
	if runeAt(source, origin+1) == '\\' {
		cursor := origin + tripleQuoteLength
		for cursor < len(source) && source[cursor] != '\'' {
			cursor++
		}
		return cursor + 1
	}
	if origin+2 < len(source) && source[origin+2] == '\'' {
		return origin + tripleQuoteLength
	}
	return origin + 1
}

func countHashes(source []rune, origin int) int {
	hashes := 0
	for runeAt(source, origin+hashes) == '#' {
		hashes++
	}
	return hashes
}

var (
	rawPrefixes  = map[string]bool{"r": true, "br": true, "cr": true}
	bytePrefixes = map[string]bool{"b": true, "c": true}
)

func endOfIdentifierOrPrefixedLiteral(source []rune, origin int) int {
	finish := origin
	for finish < len(source) && isWord(source[finish]) {
		finish++
	}
	if literalEnd, prefixed := prefixedLiteralEnd(source, string(source[origin:finish]), finish); prefixed {
		return literalEnd
	}
	return finish
}

func prefixedLiteralEnd(source []rune, lexeme string, finish int) (int, bool) {
	rawCapable := rawPrefixes[lexeme]
	if rawCapable {
		hashes := countHashes(source, finish)
		if runeAt(source, finish+hashes) == '"' {
			return endOfRawString(source, finish+hashes+1, hashes), true
		}
	}
	if (bytePrefixes[lexeme] || rawCapable) && runeAt(source, finish) == '"' {
		return endOfEscapedString(source, finish+1), true
	}
	if lexeme == "b" && runeAt(source, finish) == '\'' {
		return endOfQuoteOrLifetime(source, finish), true
	}
	return 0, false
}
