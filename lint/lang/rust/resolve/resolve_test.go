package resolve_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/resolve"
)

func references(config resolve.Config, sources map[string]string, target string) []string {
	files := make([]resolve.File, 0, len(sources))
	for name, source := range sources {
		files = append(files, resolve.Parse(name, source))
	}
	crate := resolve.Build(config, files)
	var rendered []string
	for _, reference := range crate.References(target) {
		kind := "path"
		if reference.Declaration {
			kind = "decl"
		}
		line := fmt.Sprintf("%s %s:%d", kind, reference.Location, reference.Line)
		if reference.Through != "" {
			line += " via " + reference.Through
		}
		rendered = append(rendered, line)
	}
	return rendered
}

var external = map[string]string{"infra": "infra/src", "storage": "infra/src", "flat": "flat"}

func appConfig() resolve.Config {
	return resolve.Config{Root: "app/src/lib.rs", Package: "app", Crates: external}
}

func appSources(domain map[string]string) map[string]string {
	declarations := ""
	sources := map[string]string{
		"app/src/lib.rs":                  "pub mod domain; pub mod infrastructure;",
		"app/src/infrastructure/mod.rs":   "pub mod db;",
		"app/src/infrastructure/db.rs":    "pub struct Db; pub fn connect() {}",
		"app/src/infrastructure/other.rs": "",
	}
	for name, source := range domain {
		declarations += "pub mod " + name + ";\n"
		sources["app/src/domain/"+name+".rs"] = source
	}
	sources["app/src/domain.rs"] = declarations
	return sources
}

const db = "app/src/infrastructure/db"

func TestTheCasesASubstringScannerMisses(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{"control use", "use crate::infrastructure::db::Db; pub fn f(_: Db) {}", []string{"decl " + db + ":1"}},
		{"path in a body", "pub fn f() { crate::infrastructure::db::connect(); }", []string{"path " + db + ":1"}},
		{"path in a type", "pub struct S(pub crate::infrastructure::db::Db);", []string{"path " + db + ":1"}},
		{"super from a file module", "use super::super::infrastructure::db::Db;", []string{"decl " + db + ":1"}},
		{"use inside a one line function", "pub fn f() { use crate::infrastructure::db::connect; connect(); }", []string{"decl " + db + ":1"}},
		{"use after an attribute", "#[allow(unused_imports)] use crate::infrastructure::db::Db;", []string{"decl " + db + ":1"}},
		{"after a star in a string", "pub const G: &str = \"src/*\";\nuse crate::infrastructure::db::Db;", []string{"decl " + db + ":2"}},
		{"super in an inline module", "pub mod inner {\n    use super::super::super::infrastructure::db::Db;\n}", []string{"decl " + db + ":2"}},
		{"dollar crate", "macro_rules! go { () => { $crate::infrastructure::db::connect() } }", []string{"path " + db + ":1"}},
		{"alias of the root", "use crate as root;\npub fn f() { root::infrastructure::db::connect(); }", []string{"decl app/src:1", "path " + db + ":2 via app/src"}},
		{"glob of the root", "use crate::*;\npub fn f() { infrastructure::db::connect(); }", []string{"decl app/src:1", "path " + db + ":2 via app/src"}},
		{"glob of super", "use super::super::*;\npub fn f() { infrastructure::db::connect(); }", []string{"decl app/src:1", "path " + db + ":2 via app/src"}},
		{"qualified path", "pub fn f() { <crate::infrastructure::db::Db as Default>::default(); }", []string{"path " + db + ":1"}},
		{"path attribute", "#[path = \"../infrastructure/db.rs\"]\npub mod stolen;", []string{"decl " + db + ":2"}},
		{"multiline group", "use crate::infrastructure::{\n    db::Db,\n}; pub fn f(_: Db) {}", []string{"decl " + db + ":1"}},
		{"nested comment", "/* a /* b */ use nothing; */\nuse crate::infrastructure::db::Db;", []string{"decl " + db + ":2"}},
		{"split path", "use crate::\n    infrastructure::db::Db;", []string{"decl " + db + ":1"}},
		{"text is not code", "pub const S: &str = \"\nuse crate::infrastructure::db::Db;\n\";", nil},
		{"own child named like the layer", "pub mod infrastructure { pub fn x() {} }\npub fn f() { infrastructure::x(); self::infrastructure::x(); }", []string{"path app/src/domain/subject/infrastructure:2", "path app/src/domain/subject/infrastructure:2"}},
		{"super stays inside", "use super::sibling::infrastructure::x;", []string{"decl app/src/domain/sibling/infrastructure:1"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sources := appSources(map[string]string{
				"subject": test.source,
				"sibling": "pub mod infrastructure { pub fn x() {} }",
			})

			assert.Equal(t, test.want, references(appConfig(), sources, "app/src/domain/subject.rs"))
		})
	}
}

func TestTheDomainFileItselfIsAModule(t *testing.T) {
	sources := appSources(map[string]string{"x": ""})
	sources["app/src/domain.rs"] += "pub mod zz { pub fn f() { crate::infrastructure::db::connect(); } }\nuse crate::infrastructure::db::Db as _;\n"

	got := references(appConfig(), sources, "app/src/domain.rs")

	assert.Equal(t, []string{"decl " + db + ":3", "path " + db + ":2"}, got)
}

func TestLocationOfAFileIsItsModule(t *testing.T) {
	sources := appSources(map[string]string{"x": ""})
	files := []resolve.File{}
	for name, source := range sources {
		files = append(files, resolve.Parse(name, source))
	}

	crate := resolve.Build(appConfig(), files)

	assert.Equal(t, "app/src/domain", crate.Location("app/src/domain.rs"))
	assert.Equal(t, "app/src/domain/x", crate.Location("app/src/domain/x.rs"))
	assert.Equal(t, "app/src/infrastructure", crate.Location("app/src/infrastructure/mod.rs"))
	assert.Equal(t, "app/src", crate.Location("app/src/lib.rs"))
	assert.Equal(t, "", crate.Location("app/src/unknown.rs"))
	assert.Nil(t, crate.References("app/src/unknown.rs"))
}

func TestExternalCrates(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{"use with module and item", "use infra::db::Db;", []string{"decl infra/src/db:1"}},
		{"item at the crate root", "use infra::{Db, Error};", []string{"decl infra/src:1", "decl infra/src:1"}},
		{"path by convention", "pub fn f() { infra::db::connect(); }", []string{"path infra/src/db/connect:1"}},
		{"renamed dependency", "use storage::db::Db;", []string{"decl infra/src/db:1"}},
		{"extern crate with alias", "extern crate infra as x;\npub fn f() { x::connect(); }", []string{"decl infra/src:1", "path infra/src/connect:2 via infra/src"}},
		{"extern crate of an unknown crate", "extern crate std;", nil},
		{"crate without a src directory", "use flat::storage::Db;\npub fn f() { flat::user::f(); }", []string{"decl flat/storage:1", "path flat/user/f:2"}},
		{"absolute path", "pub fn f() { ::infra::connect(); }", []string{"path infra/src/connect:1"}},
		{"absolute path to a local module is not ours", "pub fn f() { ::helper::connect(); }", nil},
		{"standard library", "use std::collections::HashMap;\nuse core::fmt;\npub fn f() { std::mem::drop(1); }", nil},
		{"unknown crate", "use serde::Serialize;\npub fn f() { other::thing(); }", nil},
		{"binding then item path", "use infra::Db;\npub fn f() { Db::new(); }", []string{"decl infra/src:1", "path infra/src:2 via infra/src"}},
		{"turbofish inner path", "pub fn f() { Vec::<infra::Db>::new(); }", []string{"path infra/src:1"}},
		{"derive and attribute macro", "#[derive(infra::Thing)]\n#[infra::main]\nstruct S;", []string{"path infra/src:1", "path infra/src/main:2"}},
		{"local module wins over a crate", "mod infra { pub fn x() {} }\npub fn f() { infra::x(); }", []string{"path app/src/domain/subject/infra:2"}},
		{"use in a function body", "pub fn f() {\n    use infra::db;\n    db::connect();\n}", []string{"decl infra/src/db:2", "path infra/src/db/connect:3 via infra/src/db"}},
		{"use in one function does not leak to another", "pub fn f() { use infra::db; }\npub fn g() { db::connect(); }", []string{"decl infra/src/db:1"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sources := appSources(map[string]string{"subject": test.source})

			assert.Equal(t, test.want, references(appConfig(), sources, "app/src/domain/subject.rs"))
		})
	}
}

func TestBindingsThroughModulesOfThisCrate(t *testing.T) {
	sources := appSources(map[string]string{
		"subject":  "use crate::platform;\npub fn f() { platform::infrastructure::x(); platform::helper(); }",
		"gatherer": "pub use infra::Db;",
		"user":     "use super::gatherer::*;\npub fn f() { Db::new(); }",
	})
	sources["app/src/lib.rs"] += " pub mod platform;"
	sources["app/src/platform.rs"] = "pub mod infrastructure;"
	sources["app/src/platform/infrastructure.rs"] = "pub fn x() {}"

	assert.Equal(t, []string{
		"decl app/src/platform:1",
		"path app/src/platform/infrastructure:2 via app/src/platform",
		"path app/src/platform:2 via app/src/platform",
	}, references(appConfig(), sources, "app/src/domain/subject.rs"))
	assert.Equal(t, []string{"decl app/src/domain/gatherer:1", "path infra/src:2 via app/src/domain/gatherer"}, references(appConfig(), sources, "app/src/domain/user.rs"))
}

func TestCyclesTerminate(t *testing.T) {
	sources := appSources(map[string]string{
		"subject": "use x as y;\nuse y as x;\npub fn f() { y::f(); x::g(); }",
		"left":    "use super::right::*;\npub fn f() { missing::f(); }",
		"right":   "use super::left::*;",
	})

	assert.Equal(t, []string{"decl app/src/domain/right:1"}, references(appConfig(), sources, "app/src/domain/left.rs"))
	assert.Empty(t, references(appConfig(), sources, "app/src/domain/subject.rs"))
}

func TestSuperFollowsTheModuleNotTheDirectory(t *testing.T) {
	config := resolve.Config{Root: "src/lib.rs"}
	sources := map[string]string{
		"src/lib.rs":             "mod domain; mod x;",
		"src/x.rs":               "",
		"src/domain/mod.rs":      "mod order; mod nested; mod model; mod z;",
		"src/domain/model.rs":    "",
		"src/domain/z.rs":        "",
		"src/domain/order.rs":    "use super::model::M;\nuse super::super::x::Y;\nmod inline { use super::super::z::Z; }",
		"src/domain/nested.rs":   "mod a;\nuse self::a::A;",
		"src/domain/nested/a.rs": "",
	}

	assert.Equal(t, []string{"decl src/domain/model:1", "decl src/x:2", "decl src/domain/z:3"}, references(config, sources, "src/domain/order.rs"))
	assert.Equal(t, []string{"decl src/domain/nested/a:2"}, references(config, sources, "src/domain/nested.rs"))
}

func TestItemsOfAKnownModuleAreNotModules(t *testing.T) {
	config := resolve.Config{Root: "src/lib.rs"}
	sources := map[string]string{
		"src/lib.rs":    "mod domain; use self::missing::F;",
		"src/domain.rs": "use super::other::O;\nuse self::gone::G;",
	}

	assert.Equal(t, []string{"decl src:1"}, references(config, sources, "src/lib.rs"))
	assert.Equal(t, []string{"decl src:1", "decl src/domain:2"}, references(config, sources, "src/domain.rs"))
}

func TestSuperAtTheRootResolvesToNothing(t *testing.T) {
	sources := map[string]string{"src/lib.rs": "use super::x::Y;\npub fn f() { super::g(); }"}

	assert.Empty(t, references(resolve.Config{Root: "src/lib.rs"}, sources, "src/lib.rs"))
}

func TestInlineModulesAddALevel(t *testing.T) {
	sources := map[string]string{"src/lib.rs": "mod a {\n    mod b {\n        use super::super::c::C;\n        use self::d::D;\n        mod d {}\n    }\n}\nmod c {}"}

	assert.Equal(t, []string{"decl src/c:3", "decl src/a/b/d:4"}, references(resolve.Config{Root: "src/lib.rs"}, sources, "src/lib.rs"))
}

func TestModuleFilesNotReachedByAModAreNamedByTheirPath(t *testing.T) {
	config := resolve.Config{Root: "src/lib.rs"}
	sources := map[string]string{
		"src/lib.rs":           "mod a; mod nofile;",
		"src/a.rs":             "pub fn f() { crate::b::c(); crate::nofile::d::e(); }",
		"src/b.rs":             "",
		"src/extra/deep.rs":    "use super::sibling::S;",
		"src/extra/mod.rs":     "",
		"src/extra/sibling.rs": "",
	}

	assert.Equal(t, []string{"path src/b:1", "path src/nofile/d/e:1"}, references(config, sources, "src/a.rs"))
	assert.Equal(t, []string{"decl src/extra/sibling:1"}, references(config, sources, "src/extra/deep.rs"))
}

func TestPathAttributeChangesTheLocationOfTheModule(t *testing.T) {
	config := resolve.Config{Root: "src/lib.rs"}
	sources := map[string]string{
		"src/lib.rs":              "#[path = \"elsewhere/real.rs\"]\nmod fake;",
		"src/elsewhere/real.rs":   "mod deeper;\nuse self::deeper::D;",
		"src/elsewhere/deeper.rs": "",
	}

	assert.Equal(t, []string{"decl src/elsewhere/real:2"}, references(config, sources, "src/lib.rs"))
	assert.Equal(t, []string{"decl src/elsewhere/real/deeper:2"}, references(config, sources, "src/elsewhere/real.rs"))
}

func TestWithoutARootTheCrateIsThePackageSourceDirectory(t *testing.T) {
	config := resolve.Config{Package: "core/customer/domain", Crates: map[string]string{"pg": "core/pg/src"}}
	sources := map[string]string{"core/customer/domain/src/lib.rs": "use crate::model::Customer;\nuse pg::repo::Pg;\nuse crate::Foo;\nmod model;"}

	assert.Equal(t, []string{"decl core/customer/domain/src/model:1", "decl core/pg/src/repo:2", "decl core/customer/domain/src:3"}, references(config, sources, "core/customer/domain/src/lib.rs"))
}

func TestAFileOutsideTheRootDirectoryKeepsItsOwnPlace(t *testing.T) {
	sources := map[string]string{"/tmp/x/sub/handler.rs": "use super::model;\nuse self::inner::I;"}

	got := references(resolve.Config{}, sources, "/tmp/x/sub/handler.rs")

	assert.Equal(t, []string{"decl /tmp/x/sub/model:1", "decl /tmp/x/sub/handler:2"}, got)
}

func TestItemsAreCutAtTheFirstUppercaseSegment(t *testing.T) {
	sources := appSources(map[string]string{"subject": "pub fn f() { crate::infrastructure::db::Db::connect(); crate::infrastructure::Enum::Variant(1); }"})

	assert.Equal(t, []string{"path " + db + ":1", "path app/src/infrastructure:1"}, references(appConfig(), sources, "app/src/domain/subject.rs"))
}

func TestItemsOfAKnownModuleAreTheModule(t *testing.T) {
	sources := appSources(map[string]string{"subject": "pub fn f() { crate::infrastructure::db::connect::nested(); crate::missing::a::b(); }"})

	assert.Equal(t, []string{"path " + db + ":1", "path app/src:1"}, references(appConfig(), sources, "app/src/domain/subject.rs"))
}

func TestRawIdentifiersAreOrdinaryNames(t *testing.T) {
	sources := appSources(map[string]string{"subject": "use r#infra::x;"})

	assert.Equal(t, []string{"decl infra/src/x:1"}, references(appConfig(), sources, "app/src/domain/subject.rs"))
}

func TestReferencesAreStable(t *testing.T) {
	sources := appSources(map[string]string{"subject": "use crate::a; use crate::b;"})

	first := references(appConfig(), sources, "app/src/domain/subject.rs")
	second := references(appConfig(), sources, "app/src/domain/subject.rs")

	assert.Equal(t, first, second)
	assert.Equal(t, []string{"decl app/src:1", "decl app/src:1"}, first)
}

func TestNastyButValidRust(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{"absolute path in a closure parameter", "pub fn f() { let g = |x: ::infra::Db| x; }", []string{"path infra/src:1"}},
		{"absolute path after impl generics", "impl<T> ::infra::Tr for T {}", []string{"path infra/src:1"}},
		{"module declared in a function body", "pub fn f() { mod m { pub fn x() {} } m::x(); }", []string{"path src/m:1"}},
		{"extern crate with macro use", "#[macro_use]\nextern crate infra;", []string{"decl infra/src:2"}},
		{"braces inside literals", "fn f() { let c = '{'; let s = \"}\"; let b = b'}'; let r = r#\"}\"#; }\nfn g() { db::x(); }\nuse infra::db;", []string{"decl infra/src/db:3", "path infra/src/db/x:2 via infra/src/db"}},
		{"labels and lifetimes", "fn f<'a>(x: &'a str) { 'a: { break 'a; } }\nfn g() { db::x(); }\nuse infra::db;", []string{"decl infra/src/db:3", "path infra/src/db/x:2 via infra/src/db"}},
		{"doc comments", "/// use infra::db::Db;\n//! use infra::db::Db;\n/** use infra::db::Db; */\npub fn f() {}", nil},
		{"enum discriminant", "pub enum E { A = infra::N }", []string{"path infra/src:1"}},
		{"macro rules with dollar crate", "macro_rules! m { ($($x:tt)*) => { $crate::local::f($($x)*) } }\nmod local;", []string{"path src/local/f:1"}},
		{"top level group", "use {infra::db, self::x::Y};\nmod x;", []string{"decl infra/src/db:1", "decl src/x:1"}},
		{"turbofish on a method chain", "pub fn f() { v.iter().collect::<Vec<infra::Db>>(); }", []string{"path infra/src:1"}},
		{"struct pattern", "pub fn f(v: i32) { let infra::Db { .. } = v; }", []string{"path infra/src:1"}},
		{"where clause", "pub fn f<T>() where T: infra::Tr {}", []string{"path infra/src:1"}},
		{"derive over several lines", "#[derive(\n    Debug,\n    infra::Thing,\n)]\nstruct S;", []string{"path infra/src:3"}},
		{"conditional attribute", "#[cfg_attr(test, derive(infra::X))]\nstruct S;", []string{"path infra/src:1"}},
		{"beyond the root", "use super::super::super::x::Y;", nil},
		{"shadowed by a block use", "pub fn f() { use crate::local as infra; infra::x(); }\nmod local;", []string{"decl src/local:1", "path src/local/x:1 via src/local"}},
		{"glob does not hide a declared name", "use crate::*;\nmod infra { pub fn x() {} }\npub fn f() { infra::x(); }", []string{"decl src:1", "path src/infra:3"}},
		{"unreachable code after a broken brace", "pub fn f() { } } } use infra::db::Db;", []string{"decl infra/src/db:1"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sources := map[string]string{"src/lib.rs": test.source}
			config := resolve.Config{Root: "src/lib.rs", Crates: external}

			assert.Equal(t, test.want, references(config, sources, "src/lib.rs"))
		})
	}
}

func TestNamesThatLeadNowhereAreReportedWhereTheyAreWritten(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"second extern crate", "extern crate other as o; extern crate infra as i; pub fn f() { i::db::connect(); }",
			[]string{"decl infra/src:1", "path infra/src/db/connect:1 via infra/src"}},
		{"binding of an item", "use crate::infrastructure::db::Db as D; pub fn f() { D::connect(); }",
			[]string{"decl " + db + ":1", "path " + db + ":1 via " + db}},
		{"module without a file", "pub fn f() { crate::ghost::thing::go(); }",
			[]string{"path app/src/ghost/thing/go:1"}},
		{"binding inside a module without a file", "use crate::ghost::thing as t; pub fn f() { t::go(); }",
			[]string{"decl app/src/ghost/thing:1", "path app/src/ghost/thing/go:1 via app/src/ghost/thing"}},
	}
	for _, tc := range cases {
		sources := appSources(map[string]string{"x": tc.source})
		sources["app/src/lib.rs"] += "pub mod ghost;"

		assert.Equal(t, tc.want, references(appConfig(), sources, "app/src/domain/x.rs"), tc.name)
	}
}

func TestMoreNastyButValidRust(t *testing.T) {
	config := appConfig()
	config.Crates = map[string]string{"infra": "infra/src", "try": "try/src"}
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"macro matcher is not a dependency but its body is",
			"macro_rules! m { (infra::db::Db) => { crate::infrastructure::db::connect() }; }",
			[]string{"path " + db + ":1"}},
		{"trait implemented for a foreign type",
			"impl infra::Tr for infra::X {}\n",
			[]string{"path infra/src:1", "path infra/src:1"}},
		{"async closures and blocks",
			"fn f() { let c = async || infra::db::connect(); let b = async move { infra::db::connect() }; }",
			[]string{"path infra/src/db/connect:1", "path infra/src/db/connect:1"}},
		{"const generic argument",
			"struct S<const N: usize>;\nfn f(_: S<{ infra::N }>) {}",
			[]string{"path infra/src:2"}},
		{"let else",
			"fn f() {\n    let Some(x) = infra::db::find() else { return };\n}",
			[]string{"path infra/src/db/find:2"}},
		{"nested function with its own use does not leak the binding",
			"fn a() {\n    fn b() { use infra::db::Db; }\n}\nfn c() { Db::new(); }",
			[]string{"decl infra/src/db:2"}},
		{"a local module shadows a crate",
			"mod infra { pub fn f() {} }\nfn g() { infra::f(); }",
			[]string{"path app/src/domain/x/infra:2"}},
		{"a use as shadows a crate",
			"use crate::domain as infra;\nfn g() { infra::f(); }",
			[]string{"decl app/src/domain:1", "path app/src/domain:2 via app/src/domain"}},
		{"extern blocks are not extern crates",
			"extern \"C\" { fn puts(s: *const u8); }\nextern \"C\" fn cb() { infra::db::connect(); }",
			[]string{"path infra/src/db/connect:2"}},
		{"doc attributes are text",
			"#[doc = \"infra::db::Db\"]\n#[doc(alias = \"crate::infrastructure::db\")]\npub struct S;",
			nil},
		{"a raw identifier names a crate",
			"fn f() { r#try::db::connect(); }",
			[]string{"path try/src/db/connect:1"}},
	}
	for _, tc := range cases {
		sources := appSources(map[string]string{"x": tc.source})
		assert.Equal(t, tc.want, references(config, sources, "app/src/domain/x.rs"), tc.name)
	}
}

func TestManyGlobsOfForeignNamesDoNotMultiplyTheWork(t *testing.T) {
	var source strings.Builder
	for index := range 60 {
		fmt.Fprintf(&source, "use foreign%d::prelude::*;\n", index)
	}
	source.WriteString("use crate::*;\npub fn f() { elsewhere::x(); infrastructure::db::connect(); }")
	finished := make(chan []string, 1)

	go func() {
		finished <- references(appConfig(), appSources(map[string]string{"order": source.String()}), "app/src/domain/order.rs")
	}()

	select {
	case got := <-finished:
		assert.Equal(t, []string{"decl app/src:61", "path " + db + ":62 via app/src"}, got)
	case <-time.After(10 * time.Second):
		t.Fatal("the globs of one file are still being combined with each other after ten seconds")
	}
}

func TestAGlobMayTakeItsNameFromAnotherGlobInAnyOrder(t *testing.T) {
	for _, source := range []string{
		"use crate::*;\nuse infrastructure::*;\npub fn f() { db::connect(); }",
		"use infrastructure::*;\nuse crate::*;\npub fn f() { db::connect(); }",
	} {
		got := references(appConfig(), appSources(map[string]string{"order": source}), "app/src/domain/order.rs")

		assert.Contains(t, got, "path "+db+":3 via app/src/infrastructure", source)
	}
}

func TestAGlobThroughARenamedModuleIsSeenWhateverIsWrittenFirst(t *testing.T) {
	source := "use crate::*;\nuse infrastructure as storage;\nuse storage::*;\npub fn f() { db::connect(); }"

	got := references(appConfig(), appSources(map[string]string{"order": source}), "app/src/domain/order.rs")

	assert.Contains(t, got, "path "+db+":4 via app/src/infrastructure")

	reversed := "use infrastructure as storage;\nuse storage::*;\nuse crate::*;\npub fn f() { db::connect(); }"

	got = references(appConfig(), appSources(map[string]string{"order": reversed}), "app/src/domain/order.rs")

	assert.Contains(t, got, "path "+db+":4 via app/src/infrastructure")
}
