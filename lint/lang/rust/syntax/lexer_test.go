package syntax_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/syntax"
)

func render(tokens []syntax.Token) string {
	parts := make([]string, 0, len(tokens))
	for _, token := range tokens {
		prefix := map[syntax.Kind]string{
			syntax.Ident: "", syntax.Lifetime: "'", syntax.String: "s:", syntax.Char: "c:",
			syntax.Number: "n:", syntax.Punct: "",
		}[token.Kind]
		if token.Raw {
			prefix = "r#"
		}
		parts = append(parts, fmt.Sprintf("%s%s@%d", prefix, token.Text, token.Line))
	}
	return strings.Join(parts, " ")
}

func TestTokenize(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{"identifiers and paths", "use a::b;", "use@1 a@1 ::@1 b@1 ;@1"},
		{"raw identifier", "r#type::x", "r#type@1 ::@1 x@1"},
		{"arrows", "fn f() -> X { a => b }", "fn@1 f@1 (@1 )@1 ->@1 X@1 {@1 a@1 =>@1 b@1 }@1"},
		{"greater-than stays single", "a::<B<C>>::d", "a@1 ::@1 <@1 B@1 <@1 C@1 >@1 >@1 ::@1 d@1"},
		{"lines advance", "a\nb\n\nc", "a@1 b@2 c@4"},
		{"line comment", "a // b::c\nd", "a@1 d@2"},
		{"nested block comment", "a /* b /* c */ d */ e", "a@1 e@1"},
		{"block comment with slash star slash", "a /*/ */ b", "a@1 b@1"},
		{"block comment lines", "a /* x\ny */ b", "a@1 b@2"},
		{"string", `x "a::b" y`, "x@1 s:a::b@1 y@1"},
		{"string with escaped quote", `"a\"b" c`, `s:a\"b@1 c@1`},
		{"string with escaped backslash", `"a\\" c`, `s:a\\@1 c@1`},
		{"multi-line string", "\"a\nb\" c", "s:a\nb@1 c@2"},
		{"raw string", "r#\"a \" b\"# c", "s:a \" b@1 c@1"},
		{"raw string without hashes", `r"a\" c`, `s:a\@1 c@1`},
		{"byte string", `b"x" y`, "s:x@1 y@1"},
		{"raw byte string", `br##"x"# y"## z`, `s:x"# y@1 z@1`},
		{"c string", `c"//" x`, "s://@1 x@1"},
		{"raw c string", `cr#"//"# x`, "s://@1 x@1"},
		{"byte char quote", `b'"' x`, `c:"@1 x@1`},
		{"char", `'a' x`, "c:a@1 x@1"},
		{"char quote", `'"' x`, `c:"@1 x@1`},
		{"char backslash", `'\\' x`, `c:\\@1 x@1`},
		{"char escaped quote", `'\'' x`, `c:\'@1 x@1`},
		{"char unicode escape", `'\u{1F600}' x`, `c:\u{1F600}@1 x@1`},
		{"char multibyte", "'é' x", "c:é@1 x@1"},
		{"lifetime", "&'a str", "&@1 'a@1 str@1"},
		{"static lifetime then comma", "<'static, T>", "<@1 'static@1 ,@1 T@1 >@1"},
		{"label", "'outer: loop {}", "'outer@1 :@1 loop@1 {@1 }@1"},
		{"lifetimes next to quotes", `f::<'a>("x")`, "f@1 ::@1 <@1 'a@1 >@1 (@1 s:x@1 )@1"},
		{"number", "x = 1_000u32 + 0xff;", "x@1 =@1 n:1_000u32@1 +@1 n:0xff@1 ;@1"},
		{"unterminated string", "a \"b::c", "a@1 s:b::c@1"},
		{"unterminated block comment", "a /* b::c", "a@1"},
		{"unterminated raw string", "a r#\"b", "a@1 s:b@1"},
		{"lone quote followed by text", "a ' b\nc", "a@1 '@1 b@1 c@2"},
		{"unterminated char", "a '", "a@1 '@1"},
		{"carriage returns", "a\r\nb", "a@1 b@2"},
		{"dollar", "$crate::x", "$@1 crate@1 ::@1 x@1"},
		{"ident starting with r", "bar::x r", "bar@1 ::@1 x@1 r@1"},
		{"ident r before string separated", "r \"a\"", "r@1 s:a@1"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, render(syntax.Tokenize(test.source)))
		})
	}
}

func TestTokenizeReadsALineLongerThanAScannerBuffer(t *testing.T) {
	source := "use crate::" + strings.Repeat("a", 200000) + ";"

	tokens := syntax.Tokenize(source)

	assert.Len(t, tokens, 5)
	assert.Len(t, tokens[3].Text, 200000)
}
