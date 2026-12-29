package sarif

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	fileURIPattern    = regexp.MustCompile(`file://[^\s'")]*`)
	outputTreePattern = regexp.MustCompile(`bazel-out/[^/\s'"]+/(?:bin|genfiles)/`)
	execrootPattern   = regexp.MustCompile(`(?:[^\s'"():=<>]*/)?execroot/[^/\s'"]+/`)
)

func WorkspacePath(content string) string {
	content = fileURIPattern.ReplaceAllStringFunc(content, decodeFileURI)
	for _, directory := range workingDirectories() {
		content = strings.ReplaceAll(content, directory+"/", "")
	}
	content = execrootPattern.ReplaceAllString(content, "")
	content = outputTreePattern.ReplaceAllString(content, "")
	return content
}

func decodeFileURI(uri string) string {
	path := strings.TrimPrefix(uri, "file://")
	if decoded, err := url.PathUnescape(path); err == nil {
		return decoded
	}
	return path
}

func workingDirectories() []string {
	cwd, err := os.Getwd()
	if err != nil || cwd == "/" {
		return nil
	}
	directories := []string{cwd}
	if resolved, resolveErr := filepath.EvalSymlinks(cwd); resolveErr == nil && resolved != cwd {
		directories = append(directories, resolved)
	}
	return directories
}
