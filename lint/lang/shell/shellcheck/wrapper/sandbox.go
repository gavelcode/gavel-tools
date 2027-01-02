package wrapper

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

const (
	dirPermission  = 0o755
	filePermission = 0o644
	configName     = ".shellcheckrc"
	editorconfig   = ".editorconfig"
	editorStop     = "root = true\n"
	treeDirectory  = "tree"
	homeDirectory  = "home"
)

var externalSources = regexp.MustCompile(`(external-sources=)("[^"\n]*"|'[^'\n]*'|[^\s"';#]*)`)

type sandbox struct {
	root string
	tree string
	home string
}

type placement struct {
	name    string
	content []byte
}

func newSandbox() (sandbox, error) {
	root, err := os.MkdirTemp("", "gavel-shellcheck-")
	if err != nil {
		return sandbox{}, fmt.Errorf("create sandbox: %w", err)
	}
	return sandbox{root: root, tree: filepath.Join(root, treeDirectory), home: filepath.Join(root, homeDirectory)}, nil
}

func (box sandbox) remove() { _ = os.RemoveAll(box.root) }

func (box sandbox) environment() []string {
	return []string{"HOME=" + box.home, "XDG_CONFIG_HOME=" + box.home}
}

func (box sandbox) stage(files []sourceFile, config []byte) error {
	if err := os.MkdirAll(box.home, dirPermission); err != nil {
		return fmt.Errorf("stage %s: %w", homeDirectory, err)
	}
	placements := []placement{
		{name: filepath.Join(treeDirectory, editorconfig), content: []byte(editorStop)},
	}
	if config != nil {
		placements = append(placements, placement{name: filepath.Join(treeDirectory, configName), content: rewriteConfig(config)})
	}
	for _, file := range files {
		placements = append(placements, placement{name: filepath.Join(treeDirectory, file.path), content: file.content})
	}
	for _, item := range placements {
		if err := box.place(item); err != nil {
			return fmt.Errorf("stage %s: %w", item.name, err)
		}
	}
	return nil
}

func (box sandbox) place(entry placement) error {
	target := filepath.Join(box.root, entry.name)
	if err := os.MkdirAll(filepath.Dir(target), dirPermission); err != nil {
		return err
	}
	return os.WriteFile(target, entry.content, filePermission)
}

func rewriteConfig(config []byte) []byte {
	return []byte(externalSources.ReplaceAllString(string(config), "${1}false"))
}
