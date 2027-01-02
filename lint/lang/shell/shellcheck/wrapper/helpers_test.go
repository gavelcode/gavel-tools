package wrapper

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const fakeScript = `#!/bin/sh
record='%s'
printf '%%s\n' "$@" > "$record/args"
env > "$record/env"
pwd > "$record/cwd"
find . -type f | sort > "$record/files"
if [ -f .shellcheckrc ]; then cp .shellcheckrc "$record/rc"; fi
cat "$record/stdout"
cat "$record/stderr" >&2
exit %d
`

type fakeShellcheck struct {
	t      *testing.T
	binary string
	record string
}

func newFake(t *testing.T, stdout, stderr string, exitCode int) fakeShellcheck {
	t.Helper()
	record := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(record, "stdout"), []byte(stdout), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(record, "stderr"), []byte(stderr), 0o644))
	binary := filepath.Join(record, "fake-shellcheck")
	require.NoError(t, os.WriteFile(binary, []byte(fmt.Sprintf(fakeScript, record, exitCode)), 0o755))
	return fakeShellcheck{t: t, binary: binary, record: record}
}

func (fake fakeShellcheck) saw(name string) string {
	fake.t.Helper()
	data, err := os.ReadFile(filepath.Join(fake.record, name))
	require.NoError(fake.t, err)
	return string(data)
}

func (fake fakeShellcheck) lines(name string) []string {
	fake.t.Helper()
	return strings.Split(strings.TrimSuffix(fake.saw(name), "\n"), "\n")
}

func (fake fakeShellcheck) ran() bool {
	_, err := os.Stat(filepath.Join(fake.record, "args"))
	return err == nil
}

func comment(file string, line, column, code int, level, message string) string {
	encoded, _ := json.Marshal(map[string]any{
		"file": file, "line": line, "endLine": line, "column": column, "endColumn": column + 1,
		"level": level, "code": code, "message": message, "fix": nil,
	})
	return string(encoded)
}

func json1(comments ...string) string {
	return `{"comments":[` + strings.Join(comments, ",") + `]}`
}

func workspace(t *testing.T, files map[string]string) {
	t.Helper()
	t.Chdir(t.TempDir())
	for name, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o755))
		require.NoError(t, os.WriteFile(name, []byte(content), 0o644))
	}
}

type readResult struct {
	RuleID  string `json:"ruleId"`
	Level   string `json:"level"`
	Message struct {
		Text string `json:"text"`
	} `json:"message"`
	Locations []struct {
		PhysicalLocation struct {
			ArtifactLocation struct {
				URI string `json:"uri"`
			} `json:"artifactLocation"`
			Region struct {
				StartLine   int `json:"startLine"`
				StartColumn int `json:"startColumn"`
				EndLine     int `json:"endLine"`
				EndColumn   int `json:"endColumn"`
			} `json:"region"`
		} `json:"physicalLocation"`
	} `json:"locations"`
}

func (result readResult) uri() string {
	return result.Locations[0].PhysicalLocation.ArtifactLocation.URI
}

func (result readResult) where() string {
	region := result.Locations[0].PhysicalLocation.Region
	return fmt.Sprintf("%s:%d:%d:%s", result.uri(), region.StartLine, region.StartColumn, result.RuleID)
}

type readReport struct {
	Runs []struct {
		Tool struct {
			Driver struct {
				Name  string `json:"name"`
				Rules []struct {
					ID      string `json:"id"`
					HelpURI string `json:"helpUri"`
				} `json:"rules"`
			} `json:"driver"`
		} `json:"tool"`
		Results     []readResult `json:"results"`
		Invocations []struct {
			ExecutionSuccessful bool `json:"executionSuccessful"`
			Notifications       []struct {
				Level   string `json:"level"`
				Message struct {
					Text string `json:"text"`
				} `json:"message"`
			} `json:"toolExecutionNotifications"`
		} `json:"invocations"`
	} `json:"runs"`
}

func (report readReport) results() []readResult { return report.Runs[0].Results }

func (report readReport) successful() bool { return report.Runs[0].Invocations[0].ExecutionSuccessful }

func (report readReport) notes() []string {
	var texts []string
	for _, note := range report.Runs[0].Invocations[0].Notifications {
		texts = append(texts, note.Message.Text)
	}
	return texts
}

func (report readReport) wheres() []string {
	var found []string
	for _, result := range report.results() {
		found = append(found, result.where())
	}
	return found
}

const outputPath = "out/report.sarif"

func invoke(t *testing.T, fake fakeShellcheck, extra ...string) (int, readReport) {
	t.Helper()
	arguments := append([]string{"--shellcheck", fake.binary, "--out", outputPath}, extra...)
	code := Main(arguments)
	data, err := os.ReadFile(outputPath)
	if err != nil {
		return code, readReport{}
	}
	var report readReport
	require.NoError(t, json.Unmarshal(data, &report))
	return code, report
}
