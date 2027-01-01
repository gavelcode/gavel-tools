package scope

import "github.com/gavelcode/gavel-tools/lint/lang/rust/syntax"

type parser struct {
	tokens      []syntax.Token
	pos         int
	current     *Scope
	pathAttr    string
	hasPathAttr bool
	matchers    map[int]int
}

func Parse(tokens []syntax.Token) *Scope {
	root := &Scope{Module: true}
	reader := &parser{tokens: tokens, current: root}
	for reader.pos < len(tokens) {
		reader.step()
	}
	return root
}

func (reader *parser) step() {
	token := reader.tokens[reader.pos]
	if reader.skipMatcher() || reader.item(token) {
		return
	}
	switch {
	case token.Is(syntax.Punct, "{"), token.Is(syntax.Punct, "}"), token.Is(syntax.Punct, ";"):
		reader.delimiter(token)
	case token.Is(syntax.Punct, "#"):
		reader.attribute()
	case token.Is(syntax.Punct, "::"):
		reader.colons()
	case token.Kind == syntax.Ident || token.Is(syntax.Punct, "$"):
		reader.path()
	default:
		reader.pos++
	}
}

func (reader *parser) item(token syntax.Token) bool {
	switch {
	case token.Is(syntax.Ident, "macro_rules"):
		reader.macroRules()
	case token.Is(syntax.Ident, "use"):
		reader.useDeclaration()
	case token.Is(syntax.Ident, "extern"):
		reader.externCrate()
	case token.Is(syntax.Ident, "mod"):
		reader.moduleDeclaration()
	default:
		return false
	}
	return true
}

func (reader *parser) delimiter(token syntax.Token) {
	reader.pathAttr, reader.hasPathAttr = "", false
	switch token.Text {
	case "{":
		reader.push(&Scope{})
	case "}":
		reader.pop()
	}
	reader.pos++
}

func (reader *parser) push(child *Scope) {
	child.Parent = reader.current
	reader.current.Children = append(reader.current.Children, child)
	reader.current = child
}

func (reader *parser) pop() {
	if reader.current.Parent != nil {
		reader.current = reader.current.Parent
	}
}

func (reader *parser) token(offset int) syntax.Token {
	return reader.at(reader.pos + offset)
}

const macroGroupOffset = 3

func (reader *parser) skipMatcher() bool {
	end, skipped := reader.matchers[reader.pos]
	if skipped {
		reader.pos = end
	}
	return skipped
}

func (reader *parser) macroRules() {
	groupStart := reader.pos + macroGroupOffset
	if reader.token(1).Is(syntax.Punct, "!") && reader.token(2).Kind == syntax.Ident && isOpening(reader.token(macroGroupOffset)) {
		reader.registerMatchers(groupStart + 1)
	}
	reader.pos++
}

func (reader *parser) registerMatchers(cursor int) {
	if reader.matchers == nil {
		reader.matchers = map[int]int{}
	}
	for isOpening(reader.at(cursor)) {
		end := reader.closing(cursor)
		reader.matchers[cursor] = end + 1
		if !reader.at(end+1).Is(syntax.Punct, "=>") || !isOpening(reader.at(end+2)) {
			return
		}
		cursor = reader.closing(end+2) + 1
		if reader.at(cursor).Is(syntax.Punct, ";") {
			cursor++
		}
	}
}

func (reader *parser) at(index int) syntax.Token {
	if index < 0 || index >= len(reader.tokens) {
		return syntax.Token{Kind: syntax.Punct}
	}
	return reader.tokens[index]
}

func isOpening(token syntax.Token) bool {
	return token.Is(syntax.Punct, "(") || token.Is(syntax.Punct, "[") || token.Is(syntax.Punct, "{")
}

func (reader *parser) closing(opening int) int {
	depth := 0
	for index := opening; index < len(reader.tokens); index++ {
		token := reader.tokens[index]
		switch {
		case isOpening(token):
			depth++
		case token.Is(syntax.Punct, ")") || token.Is(syntax.Punct, "]") || token.Is(syntax.Punct, "}"):
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return len(reader.tokens) - 1
}
