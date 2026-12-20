package nocomments

import "unicode"

type tokenKind int

const (
	afterOperator tokenKind = iota
	afterValue
)

var keywordsBeforeExpression = map[string]bool{
	"return": true, "typeof": true, "case": true, "in": true, "of": true,
	"delete": true, "void": true, "throw": true, "new": true, "else": true,
	"do": true, "yield": true, "await": true,
}

type scriptScan struct {
	source   []rune
	cursor   int
	previous tokenKind
	braces   []int
	depth    int
	found    []int
}

func scriptComments(source []rune) []int {
	walker := &scriptScan{source: source, previous: afterOperator}
	if hasAt(source, 0, "#!") {
		walker.cursor = endOfLine(source, 0)
	}
	for walker.cursor < len(source) {
		walker.step()
	}
	return walker.found
}

func (walker *scriptScan) step() {
	symbol := walker.source[walker.cursor]
	switch {
	case hasAt(walker.source, walker.cursor, "//"):
		walker.found = append(walker.found, walker.cursor)
		walker.cursor = endOfLine(walker.source, walker.cursor)
	case hasAt(walker.source, walker.cursor, "/*"):
		walker.found = append(walker.found, walker.cursor)
		walker.cursor = endOfBlockComment(walker.source, walker.cursor, false)
	case symbol == '\'' || symbol == '"':
		walker.cursor = endOfQuoted(walker.source, walker.cursor)
		walker.previous = afterValue
	case symbol == '`':
		walker.cursor++
		walker.continueTemplate()
	case symbol == '/' && walker.previous == afterOperator:
		walker.cursor = endOfRegex(walker.source, walker.cursor)
		walker.previous = afterValue
	default:
		walker.stepToken(symbol)
	}
}

func (walker *scriptScan) stepToken(symbol rune) {
	switch {
	case symbol == '{':
		walker.depth++
		walker.cursor++
		walker.previous = afterOperator
	case symbol == '}':
		walker.closeBrace()
	case isScriptWord(symbol):
		walker.stepWord()
	case symbol == ')' || symbol == ']':
		walker.previous = afterValue
		walker.cursor++
	case unicode.IsSpace(symbol):
		walker.cursor++
	default:
		walker.previous = afterOperator
		walker.cursor++
	}
}

func (walker *scriptScan) closeBrace() {
	if walker.depth > 0 {
		walker.depth--
	}
	walker.cursor++
	if len(walker.braces) > 0 && walker.braces[len(walker.braces)-1] == walker.depth {
		walker.braces = walker.braces[:len(walker.braces)-1]
		walker.continueTemplate()
		return
	}
	walker.previous = afterValue
}

func (walker *scriptScan) continueTemplate() {
	following, opened := scanTemplate(walker.source, walker.cursor)
	walker.cursor = following
	if opened {
		walker.braces = append(walker.braces, walker.depth)
		walker.depth++
		walker.previous = afterOperator
		return
	}
	walker.previous = afterValue
}

func (walker *scriptScan) stepWord() {
	finish := endOfWord(walker.source, walker.cursor)
	lexeme := string(walker.source[walker.cursor:finish])
	walker.previous = afterValue
	if keywordsBeforeExpression[lexeme] {
		walker.previous = afterOperator
	}
	walker.cursor = finish
}

func isScriptWord(symbol rune) bool {
	return isWord(symbol) || symbol == '$'
}

func endOfWord(source []rune, origin int) int {
	cursor := origin
	for cursor < len(source) && isScriptWord(source[cursor]) {
		cursor++
	}
	return cursor
}

func endOfQuoted(source []rune, origin int) int {
	quote := source[origin]
	for cursor := origin + 1; cursor < len(source); {
		switch source[cursor] {
		case '\\':
			cursor += 2
		case '\n':
			return cursor
		case quote:
			return cursor + 1
		default:
			cursor++
		}
	}
	return len(source)
}

func endOfRegex(source []rune, origin int) int {
	inClass := false
	for cursor := origin + 1; cursor < len(source); {
		switch {
		case source[cursor] == '\\':
			cursor += 2
		case source[cursor] == '\n':
			return cursor
		case source[cursor] == '[':
			inClass = true
			cursor++
		case source[cursor] == ']':
			inClass = false
			cursor++
		case source[cursor] == '/' && !inClass:
			return endOfWord(source, cursor+1)
		default:
			cursor++
		}
	}
	return len(source)
}

func scanTemplate(source []rune, origin int) (int, bool) {
	for cursor := origin; cursor < len(source); {
		switch {
		case source[cursor] == '\\':
			cursor += 2
		case source[cursor] == '`':
			return cursor + 1, false
		case hasAt(source, cursor, "${"):
			return cursor + 2, true
		default:
			cursor++
		}
	}
	return len(source), false
}
