package dddcheck

import (
	"slices"
	"strings"
	"unicode"
)

type tokenKind int

const (
	tokenWord tokenKind = iota
	tokenQuoted
	tokenString
	tokenPunct
)

type token struct {
	text string
	kind tokenKind
}

func (candidate token) isWord(word string) bool {
	return candidate.kind == tokenWord && strings.EqualFold(candidate.text, word)
}

func (candidate token) isPunct(mark string) bool {
	return candidate.kind == tokenPunct && candidate.text == mark
}

func (candidate token) isName() bool {
	return candidate.kind == tokenQuoted || (candidate.kind == tokenWord && startsLikeName(candidate.text))
}

func startsLikeName(word string) bool {
	first := rune(word[0])
	return first == '_' || unicode.IsLetter(first)
}

func statementStarters() []string {
	return []string{"SELECT", "INSERT", "UPDATE", "DELETE", "WITH", "MERGE", "TRUNCATE"}
}

func fragmentStarters() []string {
	return []string{"FROM", "JOIN", "LEFT", "RIGHT", "INNER", "CROSS", "FULL", "USING"}
}

func clauseWords() []string {
	return []string{
		"WHERE", "ON", "SET", "USING", "JOIN", "LEFT", "RIGHT", "INNER", "OUTER", "CROSS", "FULL", "NATURAL",
		"GROUP", "ORDER", "LIMIT", "OFFSET", "HAVING", "UNION", "INTERSECT", "EXCEPT", "RETURNING", "VALUES",
		"SELECT", "FOR", "WINDOW", "FETCH", "WITH", "CASCADE", "RESTART", "CONTINUE", "DEFAULT", "AS",
	}
}

func functionsTakingFrom() []string {
	return []string{"EXTRACT", "SUBSTRING", "TRIM", "OVERLAY", "POSITION"}
}

func isClauseWord(candidate token) bool {
	return candidate.kind == tokenWord && slices.ContainsFunc(clauseWords(), candidate.isWord)
}

func tokenize(sql string) []token {
	var tokens []token
	runes := []rune(sql)
	for position := 0; position < len(runes); {
		var produced *token
		produced, position = nextToken(runes, position)
		if produced != nil {
			tokens = append(tokens, *produced)
		}
	}
	return tokens
}

func nextToken(runes []rune, position int) (*token, int) {
	current := runes[position]
	following := rune(0)
	if position+1 < len(runes) {
		following = runes[position+1]
	}
	switch {
	case unicode.IsSpace(current):
		return nil, position + 1
	case current == '-' && following == '-':
		return nil, skipLine(runes, position)
	case current == '/' && following == '*':
		return nil, skipBlockComment(runes, position)
	case current == '"' || current == '\'':
		return readQuotedToken(runes, position)
	case isWordRune(current):
		return readWordToken(runes, position)
	}
	return &token{text: string(current), kind: tokenPunct}, position + 1
}

func readQuotedToken(runes []rune, position int) (*token, int) {
	kind := tokenQuoted
	if runes[position] == '\'' {
		kind = tokenString
	}
	content, next := readQuoted(runes, position)
	return &token{text: content, kind: kind}, next
}

func readWordToken(runes []rune, position int) (*token, int) {
	start := position
	for position < len(runes) && isWordRune(runes[position]) {
		position++
	}
	return &token{text: string(runes[start:position]), kind: tokenWord}, position
}

func isWordRune(candidate rune) bool {
	return candidate == '_' || candidate == '$' || unicode.IsLetter(candidate) || unicode.IsDigit(candidate)
}

func skipLine(runes []rune, position int) int {
	for position < len(runes) && runes[position] != '\n' {
		position++
	}
	return position
}

func skipBlockComment(runes []rune, position int) int {
	for position+1 < len(runes) {
		if runes[position] == '*' && runes[position+1] == '/' {
			return position + 2
		}
		position++
	}
	return len(runes)
}

func readQuoted(runes []rune, start int) (string, int) {
	quote := runes[start]
	var content strings.Builder
	position := start + 1
	for position < len(runes) {
		if runes[position] != quote {
			content.WriteRune(runes[position])
			position++
			continue
		}
		if position+1 < len(runes) && runes[position+1] == quote {
			content.WriteRune(quote)
			position += 2
			continue
		}
		return content.String(), position + 1
	}
	return content.String(), position
}

type scanner struct {
	tokens   []token
	ctes     map[string]bool
	tables   map[string]bool
	position int
}

func TablesNamed(literal string, defined []string) []string {
	reading := newScanner(literal)
	if reading == nil {
		return nil
	}
	reading.collectCTEs()
	for _, name := range defined {
		reading.ctes[name] = true
	}
	for reading.position = 0; reading.position < len(reading.tokens); reading.position++ {
		reading.visit()
	}
	return sortedKeys(reading.tables)
}

func CommonTableExpressions(literal string) []string {
	reading := newScanner(literal)
	if reading == nil {
		return nil
	}
	reading.collectCTEs()
	return sortedKeys(reading.ctes)
}

func newScanner(literal string) *scanner {
	tokens := tokenize(literal)
	if !startsLikeSQL(tokens) {
		return nil
	}
	return &scanner{tokens: tokens, ctes: map[string]bool{}, tables: map[string]bool{}}
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func startsLikeSQL(tokens []token) bool {
	start := 0
	for start < len(tokens) && tokens[start].isPunct("(") {
		start++
	}
	if start >= len(tokens) || tokens[start].kind != tokenWord {
		return false
	}
	first := tokens[start]
	if slices.ContainsFunc(statementStarters(), first.isWord) {
		return true
	}
	return slices.ContainsFunc(fragmentStarters(), func(word string) bool { return first.text == word })
}

func (reading *scanner) peek(offset int) token {
	if reading.position+offset < 0 || reading.position+offset >= len(reading.tokens) {
		return token{kind: tokenPunct}
	}
	return reading.tokens[reading.position+offset]
}

func (reading *scanner) collectCTEs() {
	for index, current := range reading.tokens {
		if !current.isWord("AS") {
			continue
		}
		open := index + 1
		for open < len(reading.tokens) && (reading.tokens[open].isWord("NOT") || reading.tokens[open].isWord("MATERIALIZED")) {
			open++
		}
		if open >= len(reading.tokens) || !reading.tokens[open].isPunct("(") {
			continue
		}
		if name, found := reading.nameBefore(index); found {
			reading.ctes[name] = true
		}
	}
}

func (reading *scanner) nameBefore(index int) (string, bool) {
	previous := index - 1
	if previous >= 0 && reading.tokens[previous].isPunct(")") {
		depth := 0
		for ; previous >= 0; previous-- {
			switch {
			case reading.tokens[previous].isPunct(")"):
				depth++
			case reading.tokens[previous].isPunct("("):
				depth--
			}
			if depth == 0 {
				break
			}
		}
		previous--
	}
	if previous < 0 || !reading.tokens[previous].isName() {
		return "", false
	}
	return strings.ToLower(reading.tokens[previous].text), true
}

func (reading *scanner) visit() {
	current := reading.peek(0)
	switch {
	case current.isWord("FROM"):
		reading.visitFrom()
	case current.isWord("JOIN"), current.isWord("USING"):
		reading.readTable(false)
	case current.isWord("INTO"):
		reading.visitInto()
	case current.isWord("UPDATE"):
		reading.visitUpdate()
	case current.isWord("TRUNCATE"):
		reading.visitTruncate()
	}
}

func (reading *scanner) visitFrom() {
	if reading.peek(-1).isWord("DISTINCT") || reading.insideFunctionTakingFrom() {
		return
	}
	reading.readTable(true)
}

func (reading *scanner) visitInto() {
	if reading.peek(-1).isWord("INSERT") || reading.peek(-1).isWord("MERGE") {
		reading.readTable(false, "INSERT")
	}
}

func (reading *scanner) visitUpdate() {
	if reading.peek(-1).isWord("FOR") || reading.peek(-1).isWord("DO") {
		return
	}
	reading.readTable(false, "UPDATE")
}

func (reading *scanner) visitTruncate() {
	reading.readTable(true)
}

func (reading *scanner) insideFunctionTakingFrom() bool {
	depth := 0
	for index := reading.position - 1; index >= 0; index-- {
		switch {
		case reading.tokens[index].isPunct(")"):
			depth++
		case reading.tokens[index].isPunct("("):
			if depth > 0 {
				depth--
				continue
			}
			return index > 0 && slices.ContainsFunc(functionsTakingFrom(), reading.tokens[index-1].isWord)
		}
	}
	return false
}

func (reading *scanner) readTable(several bool, variants ...string) {
	cursor := reading.position + 1
	for {
		next, ok := reading.tableAt(cursor, variants)
		if !ok {
			return
		}
		cursor = next
		if !several || cursor >= len(reading.tokens) || !reading.tokens[cursor].isPunct(",") {
			return
		}
		cursor++
	}
}

func (reading *scanner) tableAt(cursor int, variants []string) (int, bool) {
	for cursor < len(reading.tokens) && (reading.tokens[cursor].isWord("ONLY") || reading.tokens[cursor].isWord("TABLE")) {
		cursor++
	}
	table, afterName, ok := reading.nameAt(cursor)
	if !ok {
		return 0, false
	}
	insert := slices.Contains(variants, "INSERT")
	if reading.tokenAt(afterName).isPunct("(") && !insert {
		return 0, false
	}
	afterAlias := reading.skipAlias(afterName)
	if !reading.followsTable(afterAlias, variants) {
		return 0, false
	}
	if recordable(table) && !reading.ctes[table] {
		reading.tables[NormaliseTable(table)] = true
	}
	return afterAlias, true
}

func (reading *scanner) tokenAt(index int) token {
	if index < 0 || index >= len(reading.tokens) {
		return token{kind: tokenPunct}
	}
	return reading.tokens[index]
}

func (reading *scanner) nameAt(cursor int) (string, int, bool) {
	first := reading.tokenAt(cursor)
	if !first.isName() || (first.kind == tokenWord && isClauseWord(first)) || first.isWord("LATERAL") {
		return "", 0, false
	}
	parts := []string{first.text}
	cursor++
	for reading.tokenAt(cursor).isPunct(".") && reading.tokenAt(cursor+1).isName() {
		parts = append(parts, reading.tokenAt(cursor+1).text)
		cursor += 2
	}
	return strings.ToLower(strings.Join(parts, ".")), cursor, true
}

func (reading *scanner) skipAlias(cursor int) int {
	current := reading.tokenAt(cursor)
	if current.isWord("AS") && reading.tokenAt(cursor+1).isName() {
		return cursor + 2
	}
	if current.isName() && !isClauseWord(current) {
		return cursor + 1
	}
	return cursor
}

func (reading *scanner) followsTable(cursor int, variants []string) bool {
	following := reading.tokenAt(cursor)
	if slices.Contains(variants, "UPDATE") {
		return following.isWord("SET")
	}
	if cursor >= len(reading.tokens) {
		return true
	}
	if following.kind == tokenPunct {
		return slices.Contains([]string{";", ")", ",", "("}, following.text)
	}
	return isClauseWord(following)
}

func recordable(name string) bool {
	if strings.HasPrefix(name, "pg_") || strings.HasPrefix(name, "information_schema.") || strings.HasPrefix(name, "pg_catalog.") {
		return false
	}
	return !strings.Contains(name, ".pg_")
}

func NormaliseTable(name string) string {
	segments := strings.Split(strings.TrimSpace(name), ".")
	for index, segment := range segments {
		segments[index] = strings.ToLower(strings.Trim(strings.TrimSpace(segment), `"`))
	}
	if len(segments) == 2 && segments[0] == "public" {
		segments = segments[1:]
	}
	return strings.Join(segments, ".")
}
