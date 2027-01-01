package wrapper

import (
	"fmt"
	"sort"
	"strings"
)

type crateFlag map[string]string

func (f crateFlag) String() string {
	pairs := make([]string, 0, len(f))
	for name, directory := range f {
		pairs = append(pairs, name+"="+directory)
	}
	sort.Strings(pairs)
	return strings.Join(pairs, ",")
}

func (f crateFlag) Set(value string) error {
	name, directory, ok := strings.Cut(value, "=")
	if !ok || name == "" {
		return fmt.Errorf("invalid --crate %q, want name=directory of the crate root file", value)
	}
	f[name] = directory
	return nil
}
