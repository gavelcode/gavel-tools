package syntax

type Kind int

const (
	Ident Kind = iota
	Lifetime
	String
	Char
	Number
	Punct
)

type Token struct {
	Kind Kind
	Text string
	Line int
	Raw  bool
}

func (token Token) Is(kind Kind, text string) bool {
	return token.Kind == kind && token.Text == text && !token.Raw
}
