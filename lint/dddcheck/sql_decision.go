package dddcheck

import (
	"regexp"
	"slices"
	"strings"
)

const castWidth = 3

const (
	identifierPattern = `(?:[A-Za-z_][A-Za-z0-9_]*|"[^"]+")`
	columnPattern     = `(?:` + identifierPattern + `(?:\.` + identifierPattern + `)*(?:::[A-Za-z_][A-Za-z0-9_]*)?)`
	operandPattern    = `(?:` + columnPattern + `|[A-Za-z_][A-Za-z0-9_]*\(\s*` + columnPattern + `\s*\))`
	valuePattern      = `(?:'(?:[^']|'')*'|\$\d+|\?|[:@][A-Za-z_][A-Za-z0-9_]*|\d+(?:\.\d+)?|TRUE|FALSE|NULL)`
	comparisonPattern = `(?:` +
		operandPattern + `\s*(?:=|<>|!=|<=|>=|<|>)\s*` + valuePattern + `|` +
		valuePattern + `\s*(?:=|<>|!=)\s*` + operandPattern + `|` +
		operandPattern + `\s+(?:NOT\s+)?IN\s*\(\s*` + valuePattern + `(?:\s*,\s*` + valuePattern + `)*\s*\)|` +
		operandPattern + `\s+(?:NOT\s+)?I?LIKE\s+` + valuePattern + `|` +
		operandPattern + `\s+IS\s+(?:NOT\s+)?(?:NULL|TRUE|FALSE))`
	termPattern     = `\(*\s*(?:NOT\s+)?` + comparisonPattern + `\s*\)*`
	fragmentPattern = `(?i)^\s*(?:(?:AND|OR|WHERE|ON|HAVING)\s+)?` + termPattern + `(?:\s+(?:AND|OR)\s+` + termPattern + `)*(?:\s+(?:AND|OR))?\s*$`
)

var (
	conditionFragment = regexp.MustCompile(fragmentPattern)
	businessWord      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_ -]*$`)
)

func SQLDecision(literal string) string {
	tokens := tokenize(literal)
	if !isStatement(tokens) && !conditionFragment.MatchString(literal) {
		return ""
	}
	return decisionIn(tokens)
}

func isStatement(tokens []token) bool {
	start := 0
	for start < len(tokens) && tokens[start].isPunct("(") {
		start++
	}
	if start >= len(tokens) || tokens[start].kind != tokenWord {
		return false
	}
	statement := tokens[start:]
	first := statement[0]
	if slices.Contains(fragmentStarters(), first.text) {
		return true
	}
	for _, kind := range statementKinds() {
		if first.isWord(kind.word) {
			return kind.holds(statement)
		}
	}
	return false
}

type statementKind struct {
	word  string
	holds func(statement []token) bool
}

func statementKinds() []statementKind {
	return []statementKind{
		{"SELECT", func(statement []token) bool { return containsWord(statement, "FROM", "CASE") }},
		{"INSERT", followedByInto},
		{"MERGE", followedByInto},
		{"UPDATE", func(statement []token) bool { return containsWord(statement, "SET") }},
		{"DELETE", func(statement []token) bool { return len(statement) > 1 && statement[1].isWord("FROM") }},
		{"WITH", func(statement []token) bool { return containsWord(statement, "AS") }},
		{"TRUNCATE", func([]token) bool { return true }},
	}
}

func followedByInto(statement []token) bool {
	return len(statement) > 1 && statement[1].isWord("INTO")
}

func containsWord(statement []token, words ...string) bool {
	return slices.ContainsFunc(statement, func(candidate token) bool {
		return slices.ContainsFunc(words, candidate.isWord)
	})
}

type decisionReading struct {
	tokens   []token
	depth    int
	setDepth int
}

func decisionIn(tokens []token) string {
	reading := &decisionReading{tokens: tokens, setDepth: -1}
	for position, current := range tokens {
		reading.track(current)
		if current.isWord("CASE") && reading.closesCase(position) {
			return "CASE ... END"
		}
		if decision := reading.comparisonAt(position); decision != "" {
			return decision
		}
	}
	return ""
}

func (reading *decisionReading) track(current token) {
	switch {
	case current.isPunct("("):
		reading.depth++
	case current.isPunct(")"):
		reading.depth--
		if reading.depth < reading.setDepth {
			reading.setDepth = -1
		}
	case current.isWord("SET"):
		reading.setDepth = reading.depth
	case current.isWord("WHERE"), current.isWord("FROM"), current.isWord("RETURNING"):
		if reading.depth == reading.setDepth {
			reading.setDepth = -1
		}
	}
}

func (reading *decisionReading) closesCase(position int) bool {
	sawWhen := false
	for _, later := range reading.tokens[position+1:] {
		switch {
		case later.isWord("WHEN"):
			sawWhen = true
		case later.isWord("END"):
			return sawWhen
		}
	}
	return false
}

func (reading *decisionReading) at(position int) token {
	if position < 0 || position >= len(reading.tokens) {
		return token{kind: tokenPunct}
	}
	return reading.tokens[position]
}

func (reading *decisionReading) comparisonAt(position int) string {
	current := reading.at(position)
	switch {
	case current.isPunct("=") && !slices.ContainsFunc([]string{"<", ">", ":"}, reading.at(position-1).isPunct) && !reading.at(position+1).isPunct(">"):
		if reading.depth == reading.setDepth {
			return ""
		}
		if reading.at(position - 1).isPunct("!") {
			return reading.equality(position-2, position+1, "!=")
		}
		return reading.equality(position-1, position+1, "=")
	case current.isPunct("<") && reading.at(position+1).isPunct(">"):
		return reading.equality(position-1, position+2, "<>")
	case current.isWord("IN") && reading.at(position+1).isPunct("("):
		return reading.membership(position)
	}
	return ""
}

func (reading *decisionReading) equality(leftEnd, rightStart int, operator string) string {
	column, isColumn := reading.operandEndingAt(leftEnd)
	right := reading.at(rightStart)
	if isColumn && right.kind == tokenString && isBusinessWord(right.text) {
		return column + " " + operator + " " + quote(right.text)
	}
	left := reading.at(leftEnd)
	if left.kind == tokenString && isBusinessWord(left.text) && !isColumn {
		if other, found := reading.operandStartingAt(rightStart); found {
			return other + " " + operator + " " + quote(left.text)
		}
	}
	return ""
}

func (reading *decisionReading) membership(position int) string {
	negated := reading.at(position - 1).isWord("NOT")
	leftEnd := position - 1
	operator := "IN"
	if negated {
		leftEnd--
		operator = "NOT IN"
	}
	column, isColumn := reading.operandEndingAt(leftEnd)
	if !isColumn {
		return ""
	}
	listed, words := reading.listedAfter(position + 2)
	if !words {
		return ""
	}
	return column + " " + operator + " (" + strings.Join(listed, ", ") + ")"
}

func (reading *decisionReading) listedAfter(start int) ([]string, bool) {
	var listed []string
	words := false
	for cursor := start; cursor < len(reading.tokens) && !reading.at(cursor).isPunct(")"); cursor++ {
		element := reading.at(cursor)
		switch {
		case element.isPunct(","):
		case element.kind == tokenString:
			listed = append(listed, quote(element.text))
			words = words || isBusinessWord(element.text)
		default:
			listed = append(listed, element.text)
		}
	}
	return listed, words
}

func (reading *decisionReading) operandEndingAt(endIndex int) (string, bool) {
	closing := reading.at(endIndex)
	switch {
	case closing.isPunct(")"):
		return reading.callEndingAt(endIndex)
	case closing.isName() && (closing.kind != tokenWord || !isClauseWord(closing)):
		if reading.at(endIndex-1).isPunct(":") && reading.at(endIndex-2).isPunct(":") {
			base, found := reading.operandEndingAt(endIndex - castWidth)
			return base + "::" + closing.text, found
		}
		start := endIndex
		for reading.at(start-1).isPunct(".") && reading.at(start-2).isName() {
			start -= 2
		}
		return joined(reading.tokens[start : endIndex+1]), true
	}
	return "", false
}

func (reading *decisionReading) callEndingAt(endIndex int) (string, bool) {
	depth := 0
	for start := endIndex; start >= 0; start-- {
		switch {
		case reading.at(start).isPunct(")"):
			depth++
		case reading.at(start).isPunct("("):
			depth--
		}
		if depth == 0 {
			if start > 0 && isFunctionName(reading.at(start-1)) {
				return joined(reading.tokens[start-1 : endIndex+1]), true
			}
			return "", false
		}
	}
	return "", false
}

func isFunctionName(candidate token) bool {
	return candidate.kind == tokenWord && candidate.isName() && !isClauseWord(candidate) &&
		!slices.ContainsFunc([]string{"AND", "OR", "NOT", "IN", "ANY", "ALL", "EXISTS"}, candidate.isWord)
}

func (reading *decisionReading) operandStartingAt(start int) (string, bool) {
	first := reading.at(start)
	if !first.isName() || (first.kind == tokenWord && isClauseWord(first)) {
		return "", false
	}
	end := start
	for reading.at(end+1).isPunct(".") && reading.at(end+2).isName() {
		end += 2
	}
	return joined(reading.tokens[start : end+1]), true
}

func joined(tokens []token) string {
	var text strings.Builder
	for _, current := range tokens {
		text.WriteString(current.text)
	}
	return text.String()
}

func isBusinessWord(text string) bool {
	return businessWord.MatchString(text)
}

func quote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "''") + "'"
}
