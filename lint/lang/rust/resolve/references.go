package resolve

import (
	"path/filepath"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/scope"
)

type Reference struct {
	Location    string
	Line        int
	Declaration bool
	Through     string
}

func (crate *Crate) Location(source string) string {
	if owner := crate.fileModule[filepath.ToSlash(source)]; owner != nil {
		return owner.location
	}
	return ""
}

func (crate *Crate) References(source string) []Reference {
	syntaxTree := crate.files[filepath.ToSlash(source)]
	if syntaxTree == nil {
		return nil
	}
	var references []Reference
	finder := crate.resolver()
	var visit func(current *scope.Scope)
	visit = func(current *scope.Scope) {
		references = append(references, finder.inside(current)...)
		for _, child := range current.Children {
			visit(child)
		}
	}
	visit(syntaxTree)
	return references
}

func (finder *resolver) inside(current *scope.Scope) []Reference {
	var references []Reference
	for index := range current.Uses {
		usage := &current.Uses[index]
		references = appendReference(references, finder.useTarget(current, usage), usage.Line, true)
	}
	for _, extern := range current.Externs {
		target := finder.external(extern.Name)
		references = appendReference(references, target, extern.Line, true)
	}
	for _, declaration := range current.Mods {
		references = append(references, finder.pathModule(current, declaration)...)
	}
	for _, found := range current.Paths {
		target := finder.resolve(current, found.Segments, found.Absolute)
		references = appendReference(references, target, found.Line, false)
	}
	return references
}

func appendReference(references []Reference, target entity, line int, declaration bool) []Reference {
	if target.kind == foreign {
		return references
	}
	return append(references, Reference{Location: target.location(), Line: line, Declaration: declaration, Through: target.through})
}

func (finder *resolver) useTarget(current *scope.Scope, usage *scope.Use) entity {
	finder.active[usage] = true
	defer delete(finder.active, usage)
	target := finder.resolve(current, usage.Segments, usage.Absolute)
	target.through = ""
	return target
}

func (finder *resolver) pathModule(current *scope.Scope, declaration scope.Mod) []Reference {
	owner := finder.crate.owner[current.EnclosingModule()]
	if declaration.PathAttr == "" || declaration.Inline != nil || owner == nil {
		return nil
	}
	location := locationOfFile(join(owner.fileDir, declaration.PathAttr))
	return []Reference{{Location: location, Line: declaration.Line, Declaration: true}}
}
