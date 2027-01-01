package converter

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

type Levels map[string]string

var levelRow = regexp.MustCompile(`^\s+(\S+)\s+(allow|warn|deny|forbid)\s`)

func ParseLevels(help string) Levels {
	levels := Levels{}
	for _, line := range strings.Split(help, "\n") {
		row := levelRow.FindStringSubmatch(line)
		if row == nil {
			continue
		}
		if level := reportedLevel(row[2]); level != "" {
			levels[strings.ReplaceAll(row[1], "-", "_")] = level
		}
	}
	return levels
}

func reportedLevel(configured string) string {
	switch configured {
	case "deny", "forbid":
		return "error"
	case "warn":
		return "warning"
	}
	return ""
}

var errNoLints = errors.New("it printed no lints")

func LoadLevels(driver string) (Levels, error) {
	var stdout, stderr bytes.Buffer
	command := exec.Command(driver, "-Whelp")
	command.Env = []string{}
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	levels := ParseLevels(stdout.String())
	if len(levels) == 0 {
		return nil, errNoLints
	}
	return levels, nil
}
