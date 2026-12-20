package nocomments

import "strings"

type yamlScan struct {
	source      []rune
	quote       rune
	blockParent int
	found       []int
}

const noBlock = -1

func yamlComments(source []rune) []int {
	walker := &yamlScan{source: source, blockParent: noBlock}
	start := 0
	for start <= len(source) {
		finish := endOfLine(source, start)
		walker.lineRunes(start, finish)
		start = finish + 1
	}
	return walker.found
}

func (walker *yamlScan) lineRunes(start, finish int) {
	lineRunes := walker.source[start:finish]
	indent := 0
	for indent < len(lineRunes) && lineRunes[indent] == ' ' {
		indent++
	}
	blank := indent == len(lineRunes)
	if walker.quote == 0 && walker.blockParent != noBlock && (blank || indent > walker.blockParent) {
		return
	}
	walker.blockParent = noBlock
	codeEnd := walker.scanLine(lineRunes, start)
	if walker.quote == 0 {
		walker.blockParent = blockScalarParent(string(lineRunes[:codeEnd]))
	}
}

type significant struct {
	symbol rune
	set    bool
}

func (walker *yamlScan) scanLine(lineRunes []rune, start int) int {
	var previous significant
	for cursor := 0; cursor < len(lineRunes); cursor++ {
		symbol := lineRunes[cursor]
		if walker.quote != 0 {
			cursor = walker.stepInQuote(lineRunes, cursor)
			if walker.quote == 0 {
				previous = significant{symbol: symbol, set: true}
			}
			continue
		}
		if symbol == '#' && startsAfterSpace(lineRunes, cursor) {
			walker.found = append(walker.found, start+cursor)
			return cursor
		}
		previous = walker.openQuote(previous, lineRunes, cursor)
	}
	return len(lineRunes)
}

func (walker *yamlScan) openQuote(previous significant, lineRunes []rune, cursor int) significant {
	symbol := lineRunes[cursor]
	if (symbol == '"' || symbol == '\'') && opensQuote(previous, lineRunes, cursor) {
		walker.quote = symbol
	}
	if isSpace(symbol) {
		return previous
	}
	return significant{symbol: symbol, set: true}
}

func (walker *yamlScan) stepInQuote(lineRunes []rune, cursor int) int {
	symbol := lineRunes[cursor]
	switch {
	case walker.quote == '"' && symbol == '\\':
		return cursor + 1
	case symbol != walker.quote:
		return cursor
	case walker.quote == '\'' && runeAt(lineRunes, cursor+1) == '\'':
		return cursor + 1
	}
	walker.quote = 0
	return cursor
}

func opensQuote(previous significant, lineRunes []rune, cursor int) bool {
	if !previous.set {
		return true
	}
	switch previous.symbol {
	case '[', '{', ',':
		return true
	case ':', '-', '?':
		return cursor > 0 && isSpace(lineRunes[cursor-1])
	}
	return false
}

func blockScalarParent(code string) int {
	trimmed := strings.TrimRight(code, " \t\r\n")
	fields := strings.Fields(trimmed)
	if len(fields) == 0 || !isBlockIndicator(fields[len(fields)-1]) {
		return noBlock
	}
	token := fields[len(fields)-1]
	indent := len(trimmed) - len(strings.TrimLeft(trimmed, " \t\r\n"))
	remaining := strings.TrimLeft(trimmed, " \t\r\n")
	column := indent
	lastDash := indent
	for strings.HasPrefix(remaining, "- ") {
		lastDash = column
		after := remaining[2:]
		skipped := len(after) - len(strings.TrimLeft(after, " \t\r\n"))
		column += 2 + skipped
		remaining = strings.TrimLeft(after, " \t\r\n")
	}
	if remaining == token && column != indent {
		return lastDash
	}
	return column
}

func isBlockIndicator(token string) bool {
	if len(token) > 3 || token == "" || (token[0] != '|' && token[0] != '>') {
		return false
	}
	for _, symbol := range token[1:] {
		if symbol != '-' && symbol != '+' && (symbol < '0' || symbol > '9') {
			return false
		}
	}
	return true
}
