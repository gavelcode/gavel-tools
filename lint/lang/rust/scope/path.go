package scope

import "github.com/gavelcode/gavel-tools/lint/lang/rust/syntax"

var keywords = map[string]bool{
	"as": true, "break": true, "const": true, "continue": true, "else": true, "enum": true,
	"extern": true, "false": true, "fn": true, "for": true, "if": true, "impl": true, "in": true,
	"let": true, "loop": true, "match": true, "mod": true, "move": true, "mut": true, "pub": true,
	"ref": true, "return": true, "static": true, "struct": true, "trait": true, "true": true,
	"type": true, "unsafe": true, "use": true, "where": true, "while": true, "async": true,
	"await": true, "dyn": true, "abstract": true, "become": true, "box": true, "do": true,
	"final": true, "macro": true, "override": true, "priv": true, "typeof": true, "unsized": true,
	"virtual": true, "yield": true, "try": true,
}

func isKeyword(token syntax.Token) bool {
	return token.Kind == syntax.Ident && !token.Raw && keywords[token.Text]
}

func (reader *parser) path() {
	first := reader.tokens[reader.pos]
	if first.Is(syntax.Punct, "$") {
		reader.metavariable()
		return
	}
	if first.Is(syntax.Ident, "pub") && reader.token(1).Is(syntax.Punct, "(") && reader.token(2).Is(syntax.Ident, "in") {
		reader.skipVisibility()
		return
	}
	if isKeyword(first) || reader.afterMemberDot() {
		reader.pos++
		return
	}
	reader.record(reader.pos, false, 2)
}

func (reader *parser) afterMemberDot() bool {
	return reader.token(-1).Is(syntax.Punct, ".") && !reader.token(-2).Is(syntax.Punct, ".")
}

func (reader *parser) skipVisibility() {
	for reader.pos < len(reader.tokens) && !reader.tokens[reader.pos].Is(syntax.Punct, ")") {
		reader.pos++
	}
	reader.pos++
}

func (reader *parser) metavariable() {
	next := reader.token(1)
	if next.Is(syntax.Ident, "crate") {
		reader.record(reader.pos+1, false, 2)
		return
	}
	reader.pos += 2
}

func (reader *parser) colons() {
	if reader.continuesPath(reader.token(-1)) {
		reader.pos++
		if reader.token(0).Kind == syntax.Ident && !isKeyword(reader.token(0)) {
			reader.pos++
		}
		return
	}
	if reader.token(1).Kind == syntax.Ident && !isKeyword(reader.token(1)) {
		reader.record(reader.pos+1, true, 1)
		return
	}
	reader.pos++
}

func (reader *parser) continuesPath(previous syntax.Token) bool {
	if previous.Kind == syntax.Ident {
		return !isKeyword(previous)
	}
	if previous.Is(syntax.Punct, ">") {
		return !reader.closesImplGenerics(reader.pos - 1)
	}
	return previous.Is(syntax.Punct, ")") || previous.Is(syntax.Punct, "]")
}

func (reader *parser) closesImplGenerics(closing int) bool {
	depth := 0
	for index := closing; index >= 0; index-- {
		switch {
		case reader.tokens[index].Is(syntax.Punct, ">"):
			depth++
		case reader.tokens[index].Is(syntax.Punct, "<"):
			depth--
		}
		if depth == 0 {
			return index > 0 && reader.tokens[index-1].Is(syntax.Ident, "impl")
		}
	}
	return false
}

func (reader *parser) record(start int, absolute bool, minimum int) {
	segments := []string{reader.tokens[start].Text}
	cursor := start + 1
	for cursor+1 < len(reader.tokens) &&
		reader.tokens[cursor].Is(syntax.Punct, "::") &&
		reader.tokens[cursor+1].Kind == syntax.Ident {
		segments = append(segments, reader.tokens[cursor+1].Text)
		cursor += 2
	}
	if len(segments) >= minimum {
		reader.current.Paths = append(reader.current.Paths, Path{Segments: segments, Absolute: absolute, Line: reader.tokens[start].Line})
	}
	reader.pos = cursor
}
