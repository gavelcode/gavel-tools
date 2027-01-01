package scope

import (
	"slices"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/syntax"
)

func (reader *parser) useDeclaration() {
	keyword := reader.tokens[reader.pos]
	if reader.token(1).Is(syntax.Punct, "<") {
		reader.pos++
		return
	}
	boundary := reader.endOfUse()
	tree := &treeParser{tokens: reader.tokens[reader.pos+1 : boundary]}
	for _, leaf := range tree.item(nil, false) {
		leaf.Line = keyword.Line
		reader.current.Uses = append(reader.current.Uses, leaf)
	}
	reader.pos = boundary
	if reader.token(0).Is(syntax.Punct, ";") {
		reader.pos++
	}
}

func (reader *parser) endOfUse() int {
	depth := 0
	for boundary := reader.pos + 1; boundary < len(reader.tokens); boundary++ {
		token := reader.tokens[boundary]
		switch {
		case token.Is(syntax.Punct, "{"):
			depth++
		case token.Is(syntax.Punct, "}") && depth == 0:
			return boundary
		case token.Is(syntax.Punct, "}"):
			depth--
		case token.Is(syntax.Punct, ";") && depth == 0:
			return boundary
		}
	}
	return len(reader.tokens)
}

type treeParser struct {
	tokens []syntax.Token
	pos    int
}

func (tree *treeParser) peek(text string) bool {
	return tree.pos < len(tree.tokens) && tree.tokens[tree.pos].Is(syntax.Punct, text)
}

func (tree *treeParser) accept(text string) bool {
	if tree.peek(text) {
		tree.pos++
		return true
	}
	return false
}

func (tree *treeParser) peekIdent() bool {
	return tree.pos < len(tree.tokens) && tree.tokens[tree.pos].Kind == syntax.Ident
}

func (tree *treeParser) ident() string {
	text := tree.tokens[tree.pos].Text
	tree.pos++
	return text
}

func (tree *treeParser) item(prefix []string, absolute bool) []Use {
	segments := slices.Clone(prefix)
	absolute = tree.leadingColons(len(prefix) == 0) || absolute
	for {
		switch {
		case tree.accept("$"):
			if !tree.peekCrate() {
				return nil
			}
		case tree.peekIdent():
			segments = append(segments, tree.ident())
			if !tree.accept("::") {
				return tree.finish(segments, len(prefix), absolute)
			}
		case tree.accept("*"):
			return []Use{{Segments: segments, Absolute: absolute, Glob: true}}
		case tree.peek("{"):
			return tree.group(segments, absolute)
		default:
			return nil
		}
	}
}

func (tree *treeParser) leadingColons(significant bool) bool {
	return tree.accept("::") && significant
}

func (tree *treeParser) peekCrate() bool {
	return tree.peekIdent() && tree.tokens[tree.pos].Text == "crate"
}

func (tree *treeParser) finish(segments []string, prefixLength int, absolute bool) []Use {
	if len(segments) > prefixLength+1 || prefixLength == 0 || segments[len(segments)-1] != "self" {
		return []Use{tree.binding(segments, absolute)}
	}
	return []Use{tree.binding(segments[:prefixLength], absolute)}
}

func (tree *treeParser) binding(segments []string, absolute bool) Use {
	bound := segments[len(segments)-1]
	if tree.peekIdent() && tree.tokens[tree.pos].Text == "as" {
		tree.pos++
		bound = ""
		if tree.peekIdent() {
			bound = tree.ident()
		}
		if bound == "_" {
			bound = ""
		}
	}
	return Use{Segments: segments, Absolute: absolute, Name: bound}
}

func (tree *treeParser) group(prefix []string, absolute bool) []Use {
	var leaves []Use
	tree.accept("{")
	for tree.pos < len(tree.tokens) && !tree.peek("}") {
		start := tree.pos
		leaves = append(leaves, tree.item(prefix, absolute)...)
		tree.accept(",")
		if tree.pos == start {
			tree.pos++
		}
	}
	tree.accept("}")
	return leaves
}
