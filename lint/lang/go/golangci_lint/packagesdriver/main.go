package packagesdriver

import (
	"bufio"
	"encoding/json"
	"fmt"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

var buildContext = build.Default

const (
	execrootPlaceholder   = "__BAZEL_EXECROOT__"
	workspacePlaceholder  = "__BAZEL_WORKSPACE__"
	outputBasePlaceholder = "__BAZEL_OUTPUT_BASE__"
	manifestEnv           = "GAVEL_PKG_JSON_MANIFEST"
	goRootEnv             = "GOROOT"
	stdlibDirEnv          = "GAVEL_STDLIB_PKG_DIR"
	archiveSuffix         = ".a"
	filePrefix            = "file="
	patternPrefix         = "pattern="
	recursiveSuffix       = "/..."
	testSuffix            = "_test.go"
	testMainFile          = "testmain.go"
	coverageShimSuffix    = "_coverage_shim.go"
	sdkTagsTemplate       = `{{join context.ReleaseTags ","}}` + "\n" + `{{join context.ToolTags ","}}`
	sdkProbePackage       = "unsafe"
	tagSeparator          = ","
	manifestBufferInitial = 64 * 1024
	manifestBufferMax     = 1024 * 1024
)

type FlatPackage struct {
	ID              string
	Name            string            `json:",omitempty"`
	PkgPath         string            `json:",omitempty"`
	GoFiles         []string          `json:",omitempty"`
	CompiledGoFiles []string          `json:",omitempty"`
	OtherFiles      []string          `json:",omitempty"`
	ExportFile      string            `json:",omitempty"`
	Imports         map[string]string `json:",omitempty"`
	Standard        bool              `json:",omitempty"`
}

type driverResponse struct {
	Compiler string
	Arch     string
	Roots    []string `json:",omitempty"`
	Packages []*FlatPackage
}

func Main(patterns []string) int {
	execRoot, err := os.Getwd()
	if err != nil {
		return fail(err)
	}
	sdkContext, err := sdkBuildContext(os.Getenv(goRootEnv))
	if err != nil {
		fmt.Fprintf(os.Stderr, "packagesdriver: falling back to the driver's own build context: %v\n", err)
	}
	buildContext = sdkContext
	resp, err := run(os.Getenv(manifestEnv), os.Getenv(stdlibDirEnv), execRoot, patterns)
	if err != nil {
		return fail(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(resp); err != nil {
		return fail(err)
	}
	return 0
}

func fail(err error) int {
	fmt.Fprintf(os.Stderr, "packagesdriver: %v\n", err)
	return 1
}

func sdkBuildContext(goRoot string) (build.Context, error) {
	if goRoot == "" {
		return build.Default, fmt.Errorf("%s is not set", goRootEnv)
	}
	query := exec.Command(filepath.Join(goRoot, "bin", "go"), "list", "-f", sdkTagsTemplate, sdkProbePackage)
	query.Dir = goRoot
	query.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	output, err := query.Output()
	if err != nil {
		return build.Default, fmt.Errorf("query SDK build context: %w", err)
	}
	releaseLine, toolLine, _ := strings.Cut(strings.TrimRight(string(output), "\n"), "\n")
	if releaseLine == "" {
		return build.Default, fmt.Errorf("SDK reported no release tags")
	}
	sdkContext := build.Default
	sdkContext.ReleaseTags = strings.Split(releaseLine, tagSeparator)
	sdkContext.ToolTags = nil
	if toolLine != "" {
		sdkContext.ToolTags = strings.Split(toolLine, tagSeparator)
	}
	return sdkContext, nil
}

func run(manifestPath, stdlibDir, execRoot string, patterns []string) (*driverResponse, error) {
	if manifestPath == "" {
		return nil, fmt.Errorf("missing %s", manifestEnv)
	}
	jsonFiles, err := readManifest(manifestPath)
	if err != nil {
		return nil, err
	}

	packages, err := loadPackages(jsonFiles, execRoot)
	if err != nil {
		return nil, err
	}

	assignStdlibExports(packages, absoluteStdlibDir(stdlibDir, execRoot))

	stdlibByPath := map[string]string{}
	for _, flatPackage := range packages {
		if flatPackage.Standard {
			stdlibByPath[flatPackage.PkgPath] = flatPackage.ID
		}
	}

	fileSet := token.NewFileSet()
	var extras []*FlatPackage
	for _, flatPackage := range packages {
		resolveImports(flatPackage, stdlibByPath, fileSet)
		if xtest := moveTestFiles(flatPackage, fileSet); xtest != nil {
			extras = append(extras, xtest)
		}
	}
	packages = append(packages, extras...)

	return &driverResponse{
		Compiler: "gc",
		Arch:     runtime.GOARCH,
		Roots:    matchRoots(patterns, packages, execRoot),
		Packages: packages,
	}, nil
}

func assignStdlibExports(packages []*FlatPackage, stdlibDir string) {
	if stdlibDir == "" {
		return
	}
	for _, flatPackage := range packages {
		if !flatPackage.Standard {
			continue
		}
		archive := filepath.Join(stdlibDir, filepath.FromSlash(flatPackage.PkgPath)+archiveSuffix)
		if _, err := os.Stat(archive); err == nil {
			flatPackage.ExportFile = archive
		}
	}
}

func absoluteStdlibDir(stdlibDir, execRoot string) string {
	if stdlibDir == "" || filepath.IsAbs(stdlibDir) {
		return stdlibDir
	}
	return filepath.Join(execRoot, stdlibDir)
}

func readManifest(path string) ([]string, error) {
	manifestFile, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open manifest: %w", err)
	}
	defer func() { _ = manifestFile.Close() }()

	var files []string
	scanner := bufio.NewScanner(manifestFile)
	scanner.Buffer(make([]byte, 0, manifestBufferInitial), manifestBufferMax)
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			files = append(files, line)
		}
	}
	return files, scanner.Err()
}

func loadPackages(jsonFiles []string, execRoot string) ([]*FlatPackage, error) {
	packagesByID := map[string]*FlatPackage{}
	var packages []*FlatPackage
	for _, jsonPath := range jsonFiles {
		jsonFile, err := os.Open(jsonPath)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", jsonPath, err)
		}
		decoder := json.NewDecoder(jsonFile)
		for decoder.More() {
			flatPackage := &FlatPackage{}
			if err := decoder.Decode(flatPackage); err != nil {
				_ = jsonFile.Close()
				return nil, fmt.Errorf("decode %s: %w", jsonPath, err)
			}
			if isGeneratedTestMain(flatPackage) {
				continue
			}
			resolvePaths(flatPackage, execRoot)
			if existing, ok := packagesByID[flatPackage.ID]; ok {
				mergePackage(existing, flatPackage)
				continue
			}
			packagesByID[flatPackage.ID] = flatPackage
			packages = append(packages, flatPackage)
		}
		_ = jsonFile.Close()
	}
	return packages, nil
}

func isGeneratedTestMain(flatPackage *FlatPackage) bool {
	files := flatPackage.CompiledGoFiles
	if len(files) == 0 {
		files = flatPackage.GoFiles
	}
	if len(files) == 0 {
		return false
	}
	for _, file := range files {
		if filepath.Base(file) != testMainFile {
			return false
		}
	}
	return true
}

func mergePackage(destination, source *FlatPackage) {
	destination.GoFiles = unionFiles(destination.GoFiles, source.GoFiles)
	destination.CompiledGoFiles = unionFiles(destination.CompiledGoFiles, source.CompiledGoFiles)
	destination.OtherFiles = unionFiles(destination.OtherFiles, source.OtherFiles)
	if destination.PkgPath == "" {
		destination.PkgPath = source.PkgPath
	}
	if destination.ExportFile == "" {
		destination.ExportFile = source.ExportFile
	}
	for importPath, packageID := range source.Imports {
		if destination.Imports == nil {
			destination.Imports = map[string]string{}
		}
		if _, ok := destination.Imports[importPath]; !ok {
			destination.Imports[importPath] = packageID
		}
	}
}

func unionFiles(first, second []string) []string {
	seen := map[string]bool{}
	union := make([]string, 0, len(first)+len(second))
	for _, file := range append(append([]string{}, first...), second...) {
		if !seen[file] {
			seen[file] = true
			union = append(union, file)
		}
	}
	return union
}

func resolvePaths(flatPackage *FlatPackage, execRoot string) {
	resolveSlice(flatPackage.GoFiles, execRoot)
	resolveSlice(flatPackage.CompiledGoFiles, execRoot)
	resolveSlice(flatPackage.OtherFiles, execRoot)
	flatPackage.ExportFile = resolvePath(flatPackage.ExportFile, execRoot)
	flatPackage.GoFiles = dropGenerated(flatPackage.GoFiles)
	flatPackage.CompiledGoFiles = dropGenerated(selectedFiles(flatPackage))
}

func selectedFiles(flatPackage *FlatPackage) []string {
	if flatPackage.Standard {
		return flatPackage.CompiledGoFiles
	}
	return filterBuildTags(flatPackage.CompiledGoFiles)
}

func dropGenerated(files []string) []string {
	keptFiles := make([]string, 0, len(files))
	for _, f := range files {
		if filepath.Base(f) != testMainFile && !strings.HasSuffix(f, coverageShimSuffix) {
			keptFiles = append(keptFiles, f)
		}
	}
	return keptFiles
}

func filterBuildTags(files []string) []string {
	keptFiles := make([]string, 0, len(files))
	for _, f := range files {
		dir, name := filepath.Split(f)
		match, _ := buildContext.MatchFile(dir, name)
		if match || filepath.Ext(f) == "" || isCgoProcessed(name) {
			keptFiles = append(keptFiles, f)
		}
	}
	return keptFiles
}

func isCgoProcessed(name string) bool {
	return name == "_cgo_gotypes.go" || name == "_cgo_imports.go" || strings.HasSuffix(name, ".cgo1.go")
}

func resolveSlice(paths []string, execRoot string) {
	for i, p := range paths {
		paths[i] = resolvePath(p, execRoot)
	}
}

func resolvePath(rawPath, execRoot string) string {
	if rawPath == "" {
		return ""
	}
	for _, placeholder := range []string{execrootPlaceholder, workspacePlaceholder, outputBasePlaceholder} {
		if strings.HasPrefix(rawPath, placeholder) {
			return filepath.Join(execRoot, strings.TrimPrefix(rawPath, placeholder))
		}
	}
	return rawPath
}

func resolveImports(flatPackage *FlatPackage, stdlibByPath map[string]string, fileSet *token.FileSet) {
	for _, sourceFile := range flatPackage.CompiledGoFiles {
		astFile, err := parser.ParseFile(fileSet, sourceFile, nil, parser.ImportsOnly)
		if err != nil {
			continue
		}
		if flatPackage.Name == "" {
			flatPackage.Name = astFile.Name.Name
		}
		for _, rawImport := range astFile.Imports {
			importPath, err := strconv.Unquote(rawImport.Path.Value)
			if err != nil || importPath == "C" {
				continue
			}
			if _, ok := flatPackage.Imports[importPath]; ok {
				continue
			}
			if stdlibID, ok := stdlibByPath[importPath]; ok {
				if flatPackage.Imports == nil {
					flatPackage.Imports = map[string]string{}
				}
				flatPackage.Imports[importPath] = stdlibID
			}
		}
	}
}

func moveTestFiles(flatPackage *FlatPackage, fileSet *token.FileSet) *FlatPackage {
	internalGo, externalGo := splitExternalTests(flatPackage.Name, flatPackage.GoFiles, fileSet)
	internalCompiled, externalCompiled := splitExternalTests(flatPackage.Name, flatPackage.CompiledGoFiles, fileSet)
	if len(externalGo) == 0 && len(externalCompiled) == 0 {
		return nil
	}
	flatPackage.GoFiles = internalGo
	flatPackage.CompiledGoFiles = internalCompiled

	imports := map[string]string{}
	for importPath, packageID := range flatPackage.Imports {
		imports[importPath] = packageID
	}
	imports[flatPackage.PkgPath] = flatPackage.ID

	return &FlatPackage{
		ID:              flatPackage.ID + "_xtest",
		Name:            flatPackage.Name + "_test",
		PkgPath:         flatPackage.PkgPath + "_test",
		GoFiles:         externalGo,
		CompiledGoFiles: externalCompiled,
		OtherFiles:      flatPackage.OtherFiles,
		ExportFile:      flatPackage.ExportFile,
		Imports:         imports,
	}
}

func splitExternalTests(pkgName string, files []string, fileSet *token.FileSet) (internal, external []string) {
	for _, sourceFile := range files {
		if !strings.HasSuffix(sourceFile, testSuffix) {
			internal = append(internal, sourceFile)
			continue
		}
		astFile, err := parser.ParseFile(fileSet, sourceFile, nil, parser.PackageClauseOnly)
		if err == nil && astFile.Name.Name != pkgName {
			external = append(external, sourceFile)
		} else {
			internal = append(internal, sourceFile)
		}
	}
	return internal, external
}

func matchRoots(patterns []string, packages []*FlatPackage, execRoot string) []string {
	var roots []string
	seen := map[string]bool{}
	addRoot := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			roots = append(roots, id)
		}
	}
	for _, pattern := range patterns {
		if file, ok := strings.CutPrefix(pattern, filePrefix); ok {
			matchFile(absFrom(file, execRoot), packages, addRoot)
			continue
		}
		pattern = strings.TrimPrefix(pattern, patternPrefix)
		recursive := strings.HasSuffix(pattern, recursiveSuffix)
		directory := absFrom(strings.TrimSuffix(strings.TrimSuffix(pattern, recursiveSuffix), "/"), execRoot)
		matchDir(directory, recursive, packages, addRoot)
	}
	return roots
}

func matchFile(file string, packages []*FlatPackage, addRoot func(string)) {
	for _, flatPackage := range packages {
		for _, candidate := range append(append([]string{}, flatPackage.GoFiles...), flatPackage.CompiledGoFiles...) {
			if candidate == file {
				addRoot(flatPackage.ID)
				return
			}
		}
	}
}

func matchDir(directory string, recursive bool, packages []*FlatPackage, addRoot func(string)) {
	var matched []*FlatPackage
	for _, flatPackage := range packages {
		if flatPackage.Standard {
			continue
		}
		for _, sourceFile := range flatPackage.CompiledGoFiles {
			fileDir := filepath.Dir(sourceFile)
			if fileDir == directory || (recursive && strings.HasPrefix(fileDir, directory+string(filepath.Separator))) {
				matched = append(matched, flatPackage)
				break
			}
		}
	}
	for _, flatPackage := range withoutSuperseded(matched) {
		addRoot(flatPackage.ID)
	}
}

func withoutSuperseded(matched []*FlatPackage) []*FlatPackage {
	keptPackages := make([]*FlatPackage, 0, len(matched))
	for index, candidate := range matched {
		if !isSuperseded(index, matched) {
			keptPackages = append(keptPackages, candidate)
		}
	}
	return keptPackages
}

func isSuperseded(index int, matched []*FlatPackage) bool {
	candidate := matched[index]
	if candidate.PkgPath == "" {
		return false
	}
	for otherIndex, other := range matched {
		if otherIndex == index || other.PkgPath != candidate.PkgPath {
			continue
		}
		if !containsAll(other.CompiledGoFiles, candidate.CompiledGoFiles) {
			continue
		}
		if len(other.CompiledGoFiles) > len(candidate.CompiledGoFiles) || otherIndex < index {
			return true
		}
	}
	return false
}

func containsAll(files, wanted []string) bool {
	present := make(map[string]bool, len(files))
	for _, file := range files {
		present[file] = true
	}
	for _, file := range wanted {
		if !present[file] {
			return false
		}
	}
	return true
}

func absFrom(p, execRoot string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(execRoot, strings.TrimPrefix(p, "./"))
}
