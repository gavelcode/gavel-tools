package syntax

import "unicode"

type lexer struct {
	source []rune
	pos    int
	line   int
	tokens []Token
}

func Tokenize(source string) []Token {
	scanner := &lexer{source: []rune(source), line: 1}
	for scanner.pos < len(scanner.source) {
		scanner.next()
	}
	return scanner.tokens
}

func (scanner *lexer) next() {
	current := scanner.source[scanner.pos]
	switch {
	case unicode.IsSpace(current):
		scanner.skipTo(scanner.pos + 1)
	case scanner.at("//"):
		scanner.skipTo(scanner.endOfLine())
	case scanner.at("/*"):
		scanner.skipTo(scanner.endOfBlockComment())
	case current == '"':
		scanner.emitEscaped(scanner.pos + 1)
	case current == '\'':
		scanner.quote()
	case isIdentStart(current):
		scanner.word()
	case unicode.IsDigit(current):
		scanner.number()
	default:
		scanner.punct()
	}
}

func (scanner *lexer) at(prefix string) bool {
	return scanner.hasAt(scanner.pos, prefix)
}

func (scanner *lexer) hasAt(index int, prefix string) bool {
	for offset, expected := range prefix {
		if scanner.runeAt(index+offset) != expected {
			return false
		}
	}
	return true
}

func (scanner *lexer) runeAt(index int) rune {
	if index < 0 || index >= len(scanner.source) {
		return 0
	}
	return scanner.source[index]
}

func (scanner *lexer) skipTo(target int) {
	target = min(target, len(scanner.source))
	for _, symbol := range scanner.source[scanner.pos:target] {
		if symbol == '\n' {
			scanner.line++
		}
	}
	scanner.pos = target
}

func (scanner *lexer) endOfLine() int {
	cursor := scanner.pos
	for cursor < len(scanner.source) && scanner.source[cursor] != '\n' {
		cursor++
	}
	return cursor
}

func (scanner *lexer) endOfBlockComment() int {
	depth := 1
	cursor := scanner.pos + 2
	for cursor < len(scanner.source) {
		switch {
		case scanner.hasAt(cursor, "/*"):
			depth++
			cursor += 2
		case scanner.hasAt(cursor, "*/"):
			depth--
			cursor += 2
			if depth == 0 {
				return cursor
			}
		default:
			cursor++
		}
	}
	return len(scanner.source)
}

func (scanner *lexer) emit(kind Kind, text string, raw bool) {
	scanner.tokens = append(scanner.tokens, Token{Kind: kind, Text: text, Line: scanner.line, Raw: raw})
}

func (scanner *lexer) punct() {
	for _, pair := range []string{"::", "->", "=>"} {
		if scanner.at(pair) {
			scanner.emit(Punct, pair, false)
			scanner.pos += len(pair)
			return
		}
	}
	scanner.emit(Punct, string(scanner.source[scanner.pos]), false)
	scanner.pos++
}

func (scanner *lexer) number() {
	finish := scanner.identEnd(scanner.pos)
	scanner.emit(Number, string(scanner.source[scanner.pos:finish]), false)
	scanner.pos = finish
}

func isIdentStart(symbol rune) bool {
	return symbol == '_' || unicode.IsLetter(symbol)
}

func isIdentPart(symbol rune) bool {
	return symbol == '_' || unicode.IsLetter(symbol) || unicode.IsDigit(symbol) || unicode.IsMark(symbol)
}
