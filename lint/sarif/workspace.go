package sarif

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	fileURIPattern  = regexp.MustCompile(`file://[^\s'")]*`)
	execrootPattern = regexp.MustCompile(`(?:[^\s'"():=<>]*/)?execroot/[^/\s'"]+/`)
)

func WorkspacePath(text string) string {
	text = fileURIPattern.ReplaceAllStringFunc(text, func(uri string) string {
		path := strings.TrimPrefix(uri, "file://")
		if decoded, err := url.PathUnescape(path); err == nil {
			return decoded
		}
		return path
	})
	text = execrootPattern.ReplaceAllString(text, "")
	for _, directory := range workingDirectories() {
		text = strings.ReplaceAll(text, directory+"/", "")
	}
	return text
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
