package scope

type Scope struct {
	Module   bool
	Name     string
	Parent   *Scope
	Children []*Scope
	Uses     []Use
	Externs  []Extern
	Mods     []Mod
	Paths    []Path
}

type Use struct {
	Segments []string
	Absolute bool
	Name     string
	Glob     bool
	Line     int
}

type Extern struct {
	Name  string
	Alias string
	Line  int
}

type Mod struct {
	Name     string
	Line     int
	PathAttr string
	Inline   *Scope
}

type Path struct {
	Segments []string
	Absolute bool
	Line     int
}

func (scope *Scope) EnclosingModule() *Scope {
	current := scope
	for current.Parent != nil && !current.Module {
		current = current.Parent
	}
	return current
}
