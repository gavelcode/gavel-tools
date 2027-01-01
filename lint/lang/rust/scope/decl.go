package scope

import "github.com/gavelcode/gavel-tools/lint/lang/rust/syntax"

type expectation struct {
	kind syntax.Kind
	text string
}

var pathAttributeHead = []expectation{
	{syntax.Punct, "["},
	{syntax.Ident, "path"},
	{syntax.Punct, "="},
}

func (reader *parser) attribute() {
	literal := reader.token(len(pathAttributeHead) + 1)
	if !reader.startsWith(1, pathAttributeHead) || literal.Kind != syntax.String {
		reader.pos++
		return
	}
	reader.pathAttr, reader.hasPathAttr = literal.Text, true
	reader.pos += len(pathAttributeHead) + 2
}

func (reader *parser) startsWith(offset int, expected []expectation) bool {
	for index, want := range expected {
		if !reader.token(offset+index).Is(want.kind, want.text) {
			return false
		}
	}
	return true
}

const declarationHeadLength = 3

func (reader *parser) moduleDeclaration() {
	moduleName := reader.token(1)
	follower := reader.token(2)
	if moduleName.Kind != syntax.Ident || follower.Kind != syntax.Punct || (follower.Text != ";" && follower.Text != "{") {
		reader.pos++
		return
	}
	declaration := Mod{Name: moduleName.Text, Line: reader.tokens[reader.pos].Line, PathAttr: reader.pathAttr}
	reader.pathAttr, reader.hasPathAttr = "", false
	reader.pos += declarationHeadLength
	if follower.Text == ";" {
		reader.current.Mods = append(reader.current.Mods, declaration)
		return
	}
	body := &Scope{Module: true, Name: moduleName.Text}
	declaration.Inline = body
	reader.current.Mods = append(reader.current.Mods, declaration)
	reader.push(body)
}

func (reader *parser) externCrate() {
	crateName := reader.token(2)
	if !reader.token(1).Is(syntax.Ident, "crate") || crateName.Kind != syntax.Ident {
		reader.pos++
		return
	}
	lineNumber := reader.tokens[reader.pos].Line
	alias := crateName.Text
	reader.pos += declarationHeadLength
	if reader.token(0).Is(syntax.Ident, "as") && reader.token(1).Kind == syntax.Ident {
		alias = reader.token(1).Text
		reader.pos += 2
	}
	if alias == "_" {
		alias = ""
	}
	if crateName.Is(syntax.Ident, "self") {
		reader.current.Uses = append(reader.current.Uses, Use{Segments: []string{"crate"}, Name: alias, Line: lineNumber})
		return
	}
	reader.current.Externs = append(reader.current.Externs, Extern{Name: crateName.Text, Alias: alias, Line: lineNumber})
}
