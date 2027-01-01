package syntax

import "strings"

var (
	rawPrefixes  = map[string]bool{"r": true, "br": true, "cr": true}
	textPrefixes = map[string]bool{"b": true, "c": true}
)

func (scanner *lexer) word() {
	finish := scanner.identEnd(scanner.pos)
	lexeme := string(scanner.source[scanner.pos:finish])
	if scanner.prefixedLiteral(lexeme, finish) {
		return
	}
	scanner.emit(Ident, lexeme, false)
	scanner.pos = finish
}

func (scanner *lexer) prefixedLiteral(lexeme string, finish int) bool {
	switch {
	case rawPrefixes[lexeme] && scanner.startsRawString(finish):
		scanner.rawString(finish)
	case lexeme == "r" && scanner.runeAt(finish) == '#' && isIdentStart(scanner.runeAt(finish+1)):
		scanner.rawIdent(finish + 1)
	default:
		return scanner.quotedLiteral(lexeme, finish)
	}
	return true
}

func (scanner *lexer) quotedLiteral(lexeme string, finish int) bool {
	following := scanner.runeAt(finish)
	switch {
	case (textPrefixes[lexeme] || rawPrefixes[lexeme]) && following == '"':
		scanner.emitEscaped(finish + 1)
	case lexeme == "b" && following == '\'':
		scanner.pos = finish
		scanner.quote()
	default:
		return false
	}
	return true
}

func (scanner *lexer) identEnd(start int) int {
	finish := start
	for finish < len(scanner.source) && isIdentPart(scanner.source[finish]) {
		finish++
	}
	return finish
}

func (scanner *lexer) rawIdent(start int) {
	finish := scanner.identEnd(start)
	scanner.emit(Ident, string(scanner.source[start:finish]), true)
	scanner.pos = finish
}

func (scanner *lexer) hashesAt(start int) int {
	count := 0
	for scanner.runeAt(start+count) == '#' {
		count++
	}
	return count
}

func (scanner *lexer) startsRawString(start int) bool {
	return scanner.runeAt(start+scanner.hashesAt(start)) == '"'
}

func (scanner *lexer) rawString(start int) {
	hashes := scanner.hashesAt(start)
	contentStart := start + hashes + 1
	closing := "\"" + strings.Repeat("#", hashes)
	cursor := contentStart
	for cursor < len(scanner.source) && !scanner.hasAt(cursor, closing) {
		cursor++
	}
	scanner.emitString(contentStart, cursor)
	scanner.skipTo(min(cursor+len(closing), len(scanner.source)))
}

func (scanner *lexer) emitEscaped(contentStart int) {
	cursor := contentStart
	for cursor < len(scanner.source) && scanner.source[cursor] != '"' {
		if scanner.source[cursor] == '\\' {
			cursor++
		}
		cursor++
	}
	cursor = min(cursor, len(scanner.source))
	scanner.emitString(contentStart, cursor)
	scanner.skipTo(min(cursor+1, len(scanner.source)))
}

func (scanner *lexer) emitString(contentStart, contentEnd int) {
	contentEnd = min(contentEnd, len(scanner.source))
	scanner.emit(String, string(scanner.source[contentStart:contentEnd]), false)
	scanner.skipTo(contentStart)
}

func (scanner *lexer) quote() {
	following := scanner.runeAt(scanner.pos + 1)
	switch {
	case following == '\\':
		scanner.escapedChar()
	case scanner.runeAt(scanner.pos+2) == '\'' && following != 0:
		scanner.emit(Char, string(following), false)
		scanner.pos += plainCharLength
	case isIdentStart(following):
		finish := scanner.identEnd(scanner.pos + 1)
		scanner.emit(Lifetime, string(scanner.source[scanner.pos+1:finish]), false)
		scanner.pos = finish
	default:
		scanner.emit(Punct, "'", false)
		scanner.pos++
	}
}

const (
	plainCharLength   = 3
	escapedCharOffset = 3
)

func (scanner *lexer) escapedChar() {
	cursor := scanner.pos + escapedCharOffset
	for cursor < len(scanner.source) && scanner.source[cursor] != '\'' && scanner.source[cursor] != '\n' {
		cursor++
	}
	if scanner.runeAt(cursor) != '\'' {
		scanner.emit(Punct, "'", false)
		scanner.pos++
		return
	}
	scanner.emit(Char, string(scanner.source[scanner.pos+1:cursor]), false)
	scanner.pos = cursor + 1
}
