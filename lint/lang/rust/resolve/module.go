package resolve

import (
	"path"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/scope"
)

type module struct {
	name     string
	parent   *module
	location string
	file     string
	inline   bool
	detached bool
	fileDir  string
	tree     *scope.Scope
	children map[string]*module
}

func newModule(name string, parent *module, location string) *module {
	return &module{name: name, parent: parent, location: location, fileDir: location, children: map[string]*module{}}
}

func (mod *module) known() bool {
	return mod.file != "" || mod.inline
}

func (mod *module) up() *module {
	if mod.parent != nil {
		return mod.parent
	}
	if mod.detached {
		return &module{location: path.Dir(mod.location), fileDir: path.Dir(mod.location), detached: true, children: map[string]*module{}}
	}
	return nil
}

func (mod *module) child(name string) *module {
	if existing, found := mod.children[name]; found {
		return existing
	}
	created := newModule(name, mod, join(mod.location, name))
	mod.children[name] = created
	return created
}

func locationOfFile(file string) string {
	directory, base := path.Split(file)
	directory = strings.TrimSuffix(directory, "/")
	if base == "mod.rs" {
		return directory
	}
	return join(directory, strings.TrimSuffix(base, ".rs"))
}

func join(base string, segments ...string) string {
	parts := make([]string, 0, len(segments)+1)
	parts = append(parts, base)
	parts = append(parts, segments...)
	return path.Join(parts...)
}
