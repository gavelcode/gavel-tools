package resolve

import (
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gavelcode/gavel-tools/lint/lang/rust/scope"
	"github.com/gavelcode/gavel-tools/lint/lang/rust/syntax"
)

type Config struct {
	Root    string
	Package string
	Crates  map[string]string
}

type File struct {
	Path string
	Tree *scope.Scope
}

func Parse(filePath, source string) File {
	return File{Path: filePath, Tree: scope.Parse(syntax.Tokenize(source))}
}

type Crate struct {
	root       *module
	crates     map[string]string
	files      map[string]*scope.Scope
	owner      map[*scope.Scope]*module
	fileModule map[string]*module
	globs      map[*scope.Scope][]entity
}

func Build(config Config, files []File) *Crate {
	crate := &Crate{
		crates:     map[string]string{},
		files:      map[string]*scope.Scope{},
		owner:      map[*scope.Scope]*module{},
		fileModule: map[string]*module{},
		globs:      map[*scope.Scope][]entity{},
	}
	for name, directory := range config.Crates {
		crate.crates[name] = filepath.ToSlash(directory)
	}
	for _, file := range files {
		crate.files[filepath.ToSlash(file.Path)] = file.Tree
	}
	crate.growFrom(config)
	crate.settleGlobs()
	return crate
}

func (crate *Crate) growFrom(config Config) {
	rootFile := filepath.ToSlash(config.Root)
	rootDir := path.Join(config.Package, "src")
	if rootFile != "" {
		rootDir = path.Dir(rootFile)
	} else {
		rootFile = crate.conventionalRoot(rootDir)
	}
	crate.root = newModule("", nil, rootDir)
	crate.attachFile(crate.root, rootFile)
	crate.placeOrphans()
}

func (crate *Crate) conventionalRoot(rootDir string) string {
	for _, name := range []string{"lib.rs", "main.rs"} {
		if _, found := crate.files[join(rootDir, name)]; found {
			return join(rootDir, name)
		}
	}
	return ""
}

func (crate *Crate) attachFile(target *module, source string) {
	syntaxTree, found := crate.files[source]
	if !found || target.tree != nil {
		return
	}
	target.file = source
	target.fileDir = path.Dir(source)
	if crate.fileModule[source] != nil {
		return
	}
	crate.fileModule[source] = target
	crate.attachTree(target, syntaxTree)
}

func (crate *Crate) attachTree(target *module, tree *scope.Scope) {
	target.tree = tree
	crate.owner[tree] = target
	for _, declaration := range moduleDeclarations(tree) {
		crate.declare(target, declaration)
	}
}

func moduleDeclarations(tree *scope.Scope) []scope.Mod {
	declarations := append([]scope.Mod(nil), tree.Mods...)
	for _, child := range tree.Children {
		if !child.Module {
			declarations = append(declarations, moduleDeclarations(child)...)
		}
	}
	return declarations
}

func (crate *Crate) declare(parent *module, declaration scope.Mod) {
	child := parent.child(declaration.Name)
	if declaration.Inline != nil {
		child.inline = true
		child.fileDir = join(parent.fileDir, declaration.Name)
		crate.attachTree(child, declaration.Inline)
		return
	}
	file := crate.fileOf(parent, declaration)
	if declaration.PathAttr != "" {
		child.location = locationOfFile(file)
	}
	crate.attachFile(child, file)
}

func (crate *Crate) fileOf(parent *module, declaration scope.Mod) string {
	if declaration.PathAttr != "" {
		return join(parent.fileDir, declaration.PathAttr)
	}
	for _, candidate := range []string{declaration.Name + ".rs", declaration.Name + "/mod.rs"} {
		if _, found := crate.files[join(parent.location, candidate)]; found {
			return join(parent.location, candidate)
		}
	}
	return ""
}

func (crate *Crate) placeOrphans() {
	for _, source := range slices.Sorted(maps.Keys(crate.files)) {
		if crate.fileModule[source] == nil {
			crate.placeOrphan(source)
		}
	}
}

func (crate *Crate) placeOrphan(source string) {
	relative, inside := strings.CutPrefix(source, crate.root.location+"/")
	if !inside {
		detached := newModule("", nil, locationOfFile(source))
		detached.detached = true
		crate.attachFile(detached, source)
		return
	}
	target := crate.root
	for _, segment := range moduleSegments(relative) {
		target = target.child(segment)
	}
	crate.attachFile(target, source)
}

func moduleSegments(relative string) []string {
	segments := strings.Split(strings.TrimSuffix(relative, ".rs"), "/")
	if segments[len(segments)-1] == "mod" {
		segments = segments[:len(segments)-1]
	}
	return segments
}
