package nocomments

type jvmDialect struct {
	nestedBlocks bool
	rawEscapes   bool
}

var (
	javaDialect   = jvmDialect{nestedBlocks: false, rawEscapes: true}
	kotlinDialect = jvmDialect{nestedBlocks: true, rawEscapes: false}
)

func javaComments(source []rune) []int {
	return javaDialect.comments(source)
}

func kotlinComments(source []rune) []int {
	return kotlinDialect.comments(source)
}

func (dialect jvmDialect) comments(source []rune) []int {
	var found []int
	cursor := 0
	for cursor < len(source) {
		switch {
		case hasAt(source, cursor, "//"):
			found = append(found, cursor)
			cursor = endOfLine(source, cursor)
		case hasAt(source, cursor, "/*"):
			found = append(found, cursor)
			cursor = endOfBlockComment(source, cursor, dialect.nestedBlocks)
		case hasAt(source, cursor, "\"\"\""):
			cursor = dialect.endOfTextBlock(source, cursor)
		case source[cursor] == '"' || source[cursor] == '\'':
			cursor = endOfQuoted(source, cursor)
		default:
			cursor++
		}
	}
	return found
}

func (dialect jvmDialect) endOfTextBlock(source []rune, origin int) int {
	cursor := origin + tripleQuoteLength
	for cursor < len(source) {
		switch {
		case dialect.rawEscapes && source[cursor] == '\\':
			cursor += 2
		case hasAt(source, cursor, "\"\"\""):
			cursor += tripleQuoteLength
			for runeAt(source, cursor) == '"' && !dialect.rawEscapes {
				cursor++
			}
			return cursor
		default:
			cursor++
		}
	}
	return len(source)
}
