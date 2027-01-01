package resolve

import (
	"slices"
	"unicode"
	"unicode/utf8"
)

type kind int

const (
	foreign kind = iota
	inModule
	inExternal
)

type entity struct {
	kind    kind
	module  *module
	base    string
	tail    []string
	item    bool
	through string
}

func (target entity) location() string {
	switch target.kind {
	case inModule:
		return join(target.module.location, target.tail...)
	case inExternal:
		return join(target.base, target.tail...)
	}
	return ""
}

func (target entity) step(segment string) entity {
	if target.kind == foreign || target.item {
		return target
	}
	if startsUpper(segment) {
		target.item = true
		return target
	}
	if target.kind == inModule && len(target.tail) == 0 {
		if child, found := target.module.children[segment]; found {
			target.module = child
			return target
		}
		if target.module.known() {
			target.item = true
			return target
		}
	}
	target.tail = append(slices.Clone(target.tail), segment)
	return target
}

func (target entity) walk(segments []string) entity {
	for _, segment := range segments {
		target = target.step(segment)
	}
	return target
}

func startsUpper(segment string) bool {
	first, _ := utf8.DecodeRuneInString(segment)
	return unicode.IsUpper(first)
}
