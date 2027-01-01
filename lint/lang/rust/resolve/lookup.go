package resolve

import (
	"maps"
	"slices"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/scope"
)

type resolver struct {
	crate  *Crate
	active map[*scope.Use]bool
}

func (crate *Crate) resolver() *resolver {
	return &resolver{crate: crate, active: map[*scope.Use]bool{}}
}

func (finder *resolver) resolve(origin *scope.Scope, segments []string, absolute bool) entity {
	if len(segments) == 0 {
		return entity{}
	}
	first, remaining := segments[0], segments[1:]
	switch {
	case absolute:
		return finder.external(first).walk(remaining)
	case first == "crate":
		return entity{kind: inModule, module: finder.crate.root}.walk(remaining)
	case first == "self":
		return finder.moduleOf(origin).walk(remaining)
	case first == "super":
		return finder.parentOf(origin, segments)
	}
	return finder.lookup(origin, first).walk(remaining)
}

func (finder *resolver) moduleOf(origin *scope.Scope) entity {
	owner := finder.crate.owner[origin.EnclosingModule()]
	if owner == nil {
		return entity{}
	}
	return entity{kind: inModule, module: owner}
}

func (finder *resolver) parentOf(origin *scope.Scope, segments []string) entity {
	current := finder.moduleOf(origin)
	climbed := 0
	for climbed < len(segments) && segments[climbed] == "super" && current.kind == inModule {
		parent := current.module.up()
		if parent == nil {
			return entity{}
		}
		current.module = parent
		climbed++
	}
	return current.walk(segments[climbed:])
}

func (finder *resolver) external(wanted string) entity {
	if base, found := finder.crate.crates[wanted]; found {
		return entity{kind: inExternal, base: base}
	}
	return entity{}
}

func (finder *resolver) lookup(origin *scope.Scope, wanted string) entity {
	for current := origin; current != nil; current = current.Parent {
		if found, present := finder.inScope(current, wanted); present {
			return found
		}
		if current.Module {
			break
		}
	}
	return finder.external(wanted)
}

func (finder *resolver) inScope(current *scope.Scope, wanted string) (entity, bool) {
	if found, present := finder.binding(current, wanted); present {
		return found, true
	}
	if owner := finder.crate.owner[current]; owner != nil {
		if child, present := owner.children[wanted]; present {
			return entity{kind: inModule, module: child}, true
		}
	}
	return finder.viaGlobs(current, wanted)
}

func (finder *resolver) binding(current *scope.Scope, wanted string) (entity, bool) {
	for index := range current.Uses {
		usage := &current.Uses[index]
		if usage.Glob || usage.Name != wanted {
			continue
		}
		return finder.through(current, usage), true
	}
	for index := range current.Externs {
		extern := &current.Externs[index]
		if extern.Alias != wanted {
			continue
		}
		target := finder.external(extern.Name)
		target.through = target.location()
		return target, true
	}
	return entity{}, false
}

func (finder *resolver) through(current *scope.Scope, usage *scope.Use) entity {
	if finder.active[usage] {
		return entity{}
	}
	finder.active[usage] = true
	defer delete(finder.active, usage)
	target := finder.resolve(current, usage.Segments, usage.Absolute)
	target.through = target.location()
	return target
}

func (finder *resolver) viaGlobs(current *scope.Scope, wanted string) (entity, bool) {
	for _, target := range finder.globTargets(current) {
		if found, present := finder.inGlob(target, wanted); present {
			return found, true
		}
	}
	return entity{}, false
}

func (crate *Crate) settleGlobs() {
	for _, source := range slices.Sorted(maps.Keys(crate.files)) {
		crate.resolver().settle(crate.files[source])
	}
}

func (finder *resolver) settle(current *scope.Scope) {
	finder.globTargets(current)
	for _, child := range current.Children {
		finder.settle(child)
	}
}

func (finder *resolver) globTargets(current *scope.Scope) []entity {
	if targets, started := finder.crate.globs[current]; started {
		return targets
	}
	pending := globsOf(current)
	finder.crate.globs[current] = nil
	for advanced := true; advanced; {
		advanced = false
		var waiting []*scope.Use
		for _, usage := range pending {
			target := finder.resolve(current, usage.Segments, usage.Absolute)
			if target.kind == foreign {
				waiting = append(waiting, usage)
				continue
			}
			finder.crate.globs[current] = append(finder.crate.globs[current], target)
			advanced = true
		}
		pending = waiting
	}
	return finder.crate.globs[current]
}

func globsOf(current *scope.Scope) []*scope.Use {
	var globs []*scope.Use
	for index := range current.Uses {
		if current.Uses[index].Glob {
			globs = append(globs, &current.Uses[index])
		}
	}
	return globs
}

func (finder *resolver) inGlob(target entity, wanted string) (entity, bool) {
	if target.kind != inModule || target.item || len(target.tail) != 0 {
		return entity{}, false
	}
	through := target.location()
	if child, present := target.module.children[wanted]; present {
		return entity{kind: inModule, module: child, through: through}, true
	}
	if target.module.tree == nil {
		return entity{}, false
	}
	found, present := finder.binding(target.module.tree, wanted)
	found.through = through
	return found, present
}
