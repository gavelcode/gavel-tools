package scope_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/scope"
	"github.com/gavelcode/gavel-tools/lint/lang/rust/syntax"
)

func parse(source string) *scope.Scope {
	return scope.Parse(syntax.Tokenize(source))
}

func path(segments []string, absolute bool) string {
	joined := strings.Join(segments, "::")
	if absolute {
		return "::" + joined
	}
	return joined
}

func describe(node *scope.Scope) []string {
	var lines []string
	for _, use := range node.Uses {
		name := use.Name
		if use.Glob {
			name = "*"
		} else if name == "" {
			name = "_"
		}
		lines = append(lines, fmt.Sprintf("use %s=%s@%d", path(use.Segments, use.Absolute), name, use.Line))
	}
	for _, extern := range node.Externs {
		lines = append(lines, fmt.Sprintf("extern %s=%s@%d", extern.Name, extern.Alias, extern.Line))
	}
	for _, mod := range node.Mods {
		lines = append(lines, fmt.Sprintf("mod %s@%d path=%q inline=%t", mod.Name, mod.Line, mod.PathAttr, mod.Inline != nil))
	}
	for _, found := range node.Paths {
		lines = append(lines, fmt.Sprintf("path %s@%d", path(found.Segments, found.Absolute), found.Line))
	}
	return lines
}

func TestUseDeclarations(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{"plain", "use a::b::C;", []string{"use a::b::C=C@1"}},
		{"group", "use a::{b, c::D};", []string{"use a::b=b@1", "use a::c::D=D@1"}},
		{"self in group", "use a::b::{self, C};", []string{"use a::b=b@1", "use a::b::C=C@1"}},
		{"self only", "use a::{self};", []string{"use a=a@1"}},
		{"self with alias", "use a::{self as me};", []string{"use a=me@1"}},
		{"nested groups", "use a::{b::{C, D}, e};", []string{"use a::b::C=C@1", "use a::b::D=D@1", "use a::e=e@1"}},
		{"nested group without head", "use a::b::{{C}};", []string{"use a::b::C=C@1"}},
		{"glob", "use a::b::*;", []string{"use a::b=*@1"}},
		{"grouped glob", "use a::b::{*};", []string{"use a::b=*@1"}},
		{"alias", "use a::B as C;", []string{"use a::B=C@1"}},
		{"alias underscore", "use a::B as _;", []string{"use a::B=_@1"}},
		{"alias in group", "use a::{b as bee, c::{D as E}};", []string{"use a::b=bee@1", "use a::c::D=E@1"}},
		{"leading colons", "use ::a::B;", []string{"use ::a::B=B@1"}},
		{"leading colons inside group", "use a::{::b};", []string{"use a::b=b@1"}},
		{"crate alias", "use crate as root;", []string{"use crate=root@1"}},
		{"super chain", "use super::super::x::Y;", []string{"use super::super::x::Y=Y@1"}},
		{"empty group element", "use a::{, b};", []string{"use a::b=b@1"}},
		{"visibility", "pub use a::X;\npub(crate) use b::Y;\npub(in crate::m) use c::Z;", []string{"use a::X=X@1", "use b::Y=Y@2", "use c::Z=Z@3"}},
		{"line of the keyword", "use a::{\n    b,\n    c,\n};", []string{"use a::b=b@1", "use a::c=c@1"}},
		{"split path", "use crate::\n    infra::Db;", []string{"use crate::infra::Db=Db@1"}},
		{"comments inside", "use a::{\n// x\n b, /* y */ c };", []string{"use a::b=b@1", "use a::c=c@1"}},
		{"two on a line", "use a::b; use c::d;", []string{"use a::b=b@1", "use c::d=d@1"}},
		{"after an attribute", "#[allow(unused)] use a::B;", []string{"use a::B=B@1"}},
		{"raw identifiers", "use r#type::r#fn;", []string{"use type::fn=fn@1"}},
		{"precise capturing is not a use", "fn f<'a, T>() -> impl Sized + use<'a, T> { }", nil},
		{"raw use is not a use", "fn r#use() {}", nil},
		{"use inside a string", `const S: &str = "use a::B;";`, nil},
		{"unterminated", "use a::b", []string{"use a::b=b@1"}},
		{"unterminated group", "use a::{b, c", []string{"use a::b=b@1", "use a::c=c@1"}},
		{"metavariable", "macro_rules! m { ($p:path) => { use $p; } }", nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got []string
			for _, line := range describe(parse(test.source)) {
				if strings.HasPrefix(line, "use ") {
					got = append(got, line)
				}
			}
			assert.Equal(t, test.want, got)
		})
	}
}

func TestUseDeclarationsLiveInTheScopeThatHoldsThem(t *testing.T) {
	root := parse("use a::A;\nfn f() {\n    use b::B;\n    { use c::C; }\n}\nmod m { use d::D; fn g() { use e::E; } }")

	assert.Equal(t, []string{"use a::A=A@1", "mod m@6 path=\"\" inline=true"}, describe(root))
	assert.Equal(t, []string{"use b::B=B@3"}, describe(root.Children[0]))
	assert.Equal(t, []string{"use c::C=C@4"}, describe(root.Children[0].Children[0]))
	module := root.Children[1]
	assert.True(t, module.Module)
	assert.Equal(t, "m", module.Name)
	assert.Equal(t, []string{"use d::D=D@6"}, describe(module))
	assert.Equal(t, []string{"use e::E=E@6"}, describe(module.Children[0]))
	assert.False(t, root.Children[0].Module)
	assert.Same(t, root, root.Children[0].Parent)
}

func TestPaths(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{"expression", "fn f() { a::b::c(); }", []string{"path a::b::c@1"}},
		{"type", "struct S(pub crate::a::B);", []string{"path crate::a::B@1"}},
		{"single identifiers", "fn f(x: Db) { g(x); }", nil},
		{"qualified path", "fn f() { <crate::a::B as Default>::default(); }", []string{"path crate::a::B@1"}},
		{"qualified trait path", "fn f() { <T as a::Tr>::X::y(); }", []string{"path a::Tr@1"}},
		{"turbofish inner path", "fn f() { a::<infra::Db>::b(); }", []string{"path infra::Db@1"}},
		{"turbofish after path", "fn f() { a::b::<c::D>::e::f(); }", []string{"path a::b@1", "path c::D@1"}},
		{"turbofish on method", "fn f() { x.collect::<Vec<_>>(); }", nil},
		{"absolute after punctuation", "fn f() { g(::x::y()); }", []string{"path ::x::y@1"}},
		{"absolute after statement", "fn f() { ::x::y(); }", []string{"path ::x::y@1"}},
		{"absolute after keyword", "fn f() -> ::x::Y { return ::a::b(); }", []string{"path ::x::Y@1", "path ::a::b@1"}},
		{"absolute after arrow", "fn f() -> ::x::Y {}", []string{"path ::x::Y@1"}},
		{"absolute after fat arrow", "fn f() { match a { b => ::x::y() } }", []string{"path ::x::y@1"}},
		{"absolute after generic open", "fn f(_: Vec<::x::Y>) {}", []string{"path ::x::Y@1"}},
		{"absolute after impl generics", "impl<T: Clone, U: Tr<V>> ::infra::Tr for T {}", []string{"path ::infra::Tr@1"}},
		{"absolute after impl lifetime generics", "unsafe impl<'a> ::infra::Tr<'a> for S {}", []string{"path ::infra::Tr@1"}},
		{"continuation after a qualified path in an impl", "impl S { fn f() { <Vec<T>>::a::b(); } }", nil},
		{"continuation after identifier", "fn f() { Vec::<i32>::new(); }", nil},
		{"continuation after generic close", "fn f() { <Vec<i32>>::new(); }", nil},
		{"continuation after close paren", "fn f() { (a)::b::c(); }", nil},
		{"dollar crate", "macro_rules! m { () => { $crate::a::b() } }", []string{"path crate::a::b@1"}},
		{"macro matcher is not a path", "macro_rules! m { (infra::a) => { infra::b() }; ($x:expr, [crate::c]) => { infra::d() } }", []string{"path infra::b@1", "path infra::d@1"}},
		{"macro rule without a body", "macro_rules! m { (a::b) }", nil},
		{"macro that never closes", "macro_rules! m { (a::b) => { c::d(", []string{"path c::d@1"}},
		{"macro with parentheses", "macro_rules! m ( (x::y) => ( z::w() ); );", []string{"path z::w@1"}},
		{"metavariable path", "macro_rules! m { ($t:ty) => { $t::new() } }", nil},
		{"derive", "#[derive(Debug, infra::Thing)]\nstruct S;", []string{"path infra::Thing@1"}},
		{"attribute macro", "#[infra::main]\nfn f() {}", []string{"path infra::main@1"}},
		{"macro body", "fn f() { m!(a::b::c); }", []string{"path a::b::c@1"}},
		{"self super and Self", "fn f() { self::a(); super::b(); Self::c(); }", []string{"path self::a@1", "path super::b@1", "path Self::c@1"}},
		{"raw identifiers", "fn f() { r#type::x(); }", []string{"path type::x@1"}},
		{"line of the first token", "fn f() {\n    a\n        ::b();\n}", []string{"path a::b@2"}},
		{"not inside a string", `const S: &str = "a::b::c";`, nil},
		{"not inside a comment", "// a::b::c\n/* d::e::f */", nil},
		{"inside nested generics", "fn f() -> Result<a::B, c::D> {}", []string{"path a::B@1", "path c::D@1"}},
		{"not the use declaration itself", "use a::b::C;", nil},
		{"visibility names an ancestor, not a dependency", "pub(in crate::m) fn f() {}", nil},
		{"visibility with super names nothing", "pub(in super::super) struct S;", nil},
		{"path after a range", "fn f() { let r = 0..crate::infra::MAX; }", []string{"path crate::infra::MAX@1"}},
		{"path after an inclusive range", "fn f() { let r = 0..=infra::MAX; }", []string{"path infra::MAX@1"}},
		{"path after struct update", "fn f() { C { a, ..infra::Config::default() }; }", []string{"path infra::Config::default@1"}},
		{"method call is no path", "fn f() { x.infra::y(); }", nil},
		{"gen is a legal module name", "fn f() { gen::v1::X; }", []string{"path gen::v1::X@1"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got []string
			for _, line := range describe(allScopes(parse(test.source))) {
				if strings.HasPrefix(line, "path ") {
					got = append(got, line)
				}
			}
			assert.Equal(t, test.want, got)
		})
	}
}

func allScopes(root *scope.Scope) *scope.Scope {
	flat := &scope.Scope{}
	var collect func(node *scope.Scope)
	collect = func(node *scope.Scope) {
		flat.Paths = append(flat.Paths, node.Paths...)
		for _, child := range node.Children {
			collect(child)
		}
	}
	collect(root)
	return flat
}

func TestModuleDeclarations(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{"file module", "mod x;", []string{`mod x@1 path="" inline=false`}},
		{"public", "pub mod x;\npub(crate) mod y;", []string{`mod x@1 path="" inline=false`, `mod y@2 path="" inline=false`}},
		{"inline", "mod x { }", []string{`mod x@1 path="" inline=true`}},
		{"path attribute", "#[path = \"../f.rs\"]\nmod x;", []string{`mod x@2 path="../f.rs" inline=false`}},
		{"path attribute among others", "#[path = \"a.rs\"] #[cfg(test)] pub mod x;", []string{`mod x@1 path="a.rs" inline=false`}},
		{"path attribute does not leak", "#[path = \"a.rs\"]\nfn f() {}\nmod y;", []string{`mod y@3 path="" inline=false`}},
		{"path attribute does not leak over a semicolon", "#[path = \"a.rs\"]\nstatic X: u8 = 1;\nmod y;", []string{`mod y@3 path="" inline=false`}},
		{"extern crate", "extern crate a;", []string{"extern a=a@1"}},
		{"extern crate alias", "extern crate a as b;", []string{"extern a=b@1"}},
		{"extern crate unnamed", "extern crate a as _;", []string{"extern a=@1"}},
		{"mod keyword in a macro pattern is no module", "macro_rules! m { (mod $x:ident) => {} }", nil},
		{"extern crate self is not an external crate", "extern crate self as me;", nil},
		{"extern block", "extern \"C\" { fn f(); }", nil},
		{"identifier named mod", "fn f() { let r#mod = 1; }", nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got []string
			for _, line := range describe(parse(test.source)) {
				if strings.HasPrefix(line, "mod ") || strings.HasPrefix(line, "extern ") {
					got = append(got, line)
				}
			}
			assert.Equal(t, test.want, got)
		})
	}
}

func TestInlineModuleOwnsItsBody(t *testing.T) {
	root := parse("mod outer { mod inner; use a::A; }")

	outer := root.Mods[0].Inline
	assert.Same(t, root.Children[0], outer)
	assert.Equal(t, []string{"use a::A=A@1", `mod inner@1 path="" inline=false`}, describe(outer))
}

func TestUnbalancedBracesDoNotPanic(t *testing.T) {
	assert.NotPanics(t, func() { parse("} } fn f() { { mod m {") })
}

func TestAUseWithoutSemicolonEndsWhereItsBlockEnds(t *testing.T) {
	root := parse("mod m { use a::b }\nuse c::D;")

	assert.Equal(t, []string{"use c::D=D@2", "mod m@1 path=\"\" inline=true"}, describe(root))
	assert.Equal(t, []string{"use a::b=b@1"}, describe(root.Children[0]))
}
