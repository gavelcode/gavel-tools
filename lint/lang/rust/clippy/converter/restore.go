package converter

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/syntax"
)

type restorer struct {
	defaults   Levels
	remembered map[string]string
	sources    map[string]sourceFile
	unresolved []string
}

type sourceFile struct {
	text string
	err  error
}

func newRestorer(defaults Levels) *restorer {
	return &restorer{defaults: defaults, remembered: map[string]string{}, sources: map[string]sourceFile{}}
}

func (restored *restorer) notes() []string {
	if len(restored.unresolved) == 0 {
		return nil
	}
	return []string{fmt.Sprintf(
		"could not tell the level of %d lint(s) from the code (first: %s); the default level of each was kept",
		len(restored.unresolved), restored.unresolved[0])}
}

func (restored *restorer) source(path string) (string, error) {
	cached, found := restored.sources[path]
	if !found {
		content, err := os.ReadFile(path)
		cached = sourceFile{text: string(content), err: err}
		restored.sources[path] = cached
	}
	return cached.text, cached.err
}

func (restored *restorer) level(message rustcMessage, lintCode, reported string) string {
	if reported != "warning" {
		return reported
	}
	if noted := restored.levelFromNotes(message.Children); noted != "" {
		restored.remembered[lintCode] = noted
		return noted
	}
	if remembered, found := restored.remembered[lintCode]; found {
		return remembered
	}
	if configured, found := restored.defaults[lintCode]; found {
		return configured
	}
	return reported
}

const definedHere = "the lint level is defined here"

var (
	requestedFlag = regexp.MustCompile("^requested on the command line with `-([DFWA]) ")
	impliedFlag   = regexp.MustCompile("^`-([DFWA]) [^`]*` implied by `-[DFWA] ([^`]+)`$")
	levelKeyword  = regexp.MustCompile(`\b(deny|forbid|warn|allow|expect)\(`)
)

func (restored *restorer) levelFromNotes(children []rustcMessage) string {
	for _, child := range children {
		if level := restored.levelFromNote(child); level != "" {
			return level
		}
	}
	return ""
}

func (restored *restorer) levelFromNote(child rustcMessage) string {
	if child.Message == definedHere {
		level, err := restored.levelFromAttribute(child.Spans)
		if err != nil {
			restored.unresolved = append(restored.unresolved, err.Error())
		}
		return level
	}
	if requested := requestedFlag.FindStringSubmatch(child.Message); requested != nil {
		return levelOfFlag(requested[1])
	}
	if implied := impliedFlag.FindStringSubmatch(child.Message); implied != nil && implied[2] != "warnings" {
		return levelOfFlag(implied[1])
	}
	return ""
}

func levelOfFlag(flag string) string {
	switch flag {
	case "D", "F":
		return "error"
	case "W":
		return "warning"
	}
	return ""
}

func (restored *restorer) levelFromAttribute(spans []rustcSpan) (string, error) {
	for _, span := range spans {
		for _, source := range span.Text {
			if level := levelBefore(source); level != "" {
				return level, nil
			}
		}
	}
	var failure error
	for _, span := range spans {
		level, err := restored.levelInFile(span)
		if err == nil {
			return level, nil
		}
		failure = err
	}
	return "", failure
}

func (restored *restorer) levelInFile(location rustcSpan) (string, error) {
	where := fmt.Sprintf("%s:%d", location.FileName, location.LineStart)
	source, err := restored.source(location.FileName)
	if err != nil {
		return "", fmt.Errorf("%s: %w", where, err)
	}
	offset, found := offsetOf(source, location.LineStart, location.ColumnStart)
	if !found {
		return "", fmt.Errorf("%s: the position is not in the file", where)
	}
	tokens := syntax.Tokenize(source[:offset])
	start := lastAttribute(tokens)
	if start < 0 {
		return "", fmt.Errorf("%s: no attribute starts before it", where)
	}
	level := innermostLevel(tokens[start:])
	if level == "" {
		return "", fmt.Errorf("%s: it is not inside a level attribute", where)
	}
	return level, nil
}

func offsetOf(source string, line, column int) (int, bool) {
	offset := 0
	for current := 1; current < line; current++ {
		newline := strings.IndexByte(source[offset:], '\n')
		if newline < 0 {
			return 0, false
		}
		offset += newline + 1
	}
	for skipped := 1; skipped < column; skipped++ {
		if offset >= len(source) || source[offset] == '\n' {
			return 0, false
		}
		_, width := utf8.DecodeRuneInString(source[offset:])
		offset += width
	}
	return offset, true
}

func lastAttribute(tokens []syntax.Token) int {
	for index := len(tokens) - 1; index >= 0; index-- {
		if !tokens[index].Is(syntax.Punct, "#") {
			continue
		}
		next := index + 1
		if next < len(tokens) && tokens[next].Is(syntax.Punct, "!") {
			next++
		}
		if next < len(tokens) && tokens[next].Is(syntax.Punct, "[") {
			return index
		}
	}
	return -1
}

func innermostLevel(tokens []syntax.Token) string {
	var enclosing []string
	for index, token := range tokens {
		switch {
		case token.Is(syntax.Punct, "("):
			name := ""
			if index > 0 && tokens[index-1].Kind == syntax.Ident {
				name = tokens[index-1].Text
			}
			enclosing = append(enclosing, name)
		case token.Is(syntax.Punct, ")") && len(enclosing) > 0:
			enclosing = enclosing[:len(enclosing)-1]
		}
	}
	for index := len(enclosing) - 1; index >= 0; index-- {
		if level := reportedLevel(enclosing[index]); level != "" {
			return level
		}
	}
	return ""
}

func levelBefore(source rustcSourceText) string {
	text := source.Text
	if source.HighlightStart > 1 {
		text = string([]rune(text)[:min(source.HighlightStart-1, utf8.RuneCountInString(text))])
	}
	found := levelKeyword.FindAllStringSubmatch(text, -1)
	if len(found) == 0 {
		return ""
	}
	last := found[len(found)-1][1]
	return reportedLevel(strings.ReplaceAll(strings.ReplaceAll(last, "forbid", "deny"), "expect", "allow"))
}
