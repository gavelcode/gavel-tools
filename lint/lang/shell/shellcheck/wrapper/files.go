package wrapper

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var outputTree = regexp.MustCompile(`^bazel-out/[^/]+/(?:bin|genfiles)/`)

type sourceFile struct {
	path    string
	content []byte
	checked bool
}

func workspacePath(path string) string {
	return outputTree.ReplaceAllString(filepath.ToSlash(path), "")
}

func loadFiles(checked, context []string) ([]sourceFile, error) {
	byPath := map[string]sourceFile{}
	for _, group := range []struct {
		paths   []string
		checked bool
	}{{context, false}, {checked, true}} {
		for _, path := range group.paths {
			file, err := load(path, group.checked)
			if err != nil {
				return nil, err
			}
			byPath[file.path] = file
		}
	}
	files := make([]sourceFile, 0, len(byPath))
	for _, file := range byPath {
		files = append(files, file)
	}
	slices.SortFunc(files, func(left, right sourceFile) int { return strings.Compare(left.path, right.path) })
	return files, nil
}

func load(filePath string, checked bool) (sourceFile, error) {
	target := workspacePath(filePath)
	if !filepath.IsLocal(target) {
		return sourceFile{}, fmt.Errorf("%s is outside the workspace", filePath)
	}
	content, err := os.ReadFile(filePath)
	if err != nil {
		return sourceFile{}, fmt.Errorf("cannot read %s: %w", filePath, err)
	}
	return sourceFile{path: target, content: content, checked: checked}, nil
}
