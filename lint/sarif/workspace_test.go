package sarif

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkspacePath(t *testing.T) {
	cwd, err := os.Getwd()
	require.NoError(t, err)

	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"already relative", "web/a.ts", "web/a.ts"},
		{"file uri", "file:///ws/web/a.ts", "/ws/web/a.ts"},
		{"file uri with escapes", "file:///ws/my%20dir/a.ts", "/ws/my dir/a.ts"},
		{"execroot", "/private/var/tmp/_bazel_u/abc/sandbox/darwin-sandbox/12/execroot/_main/web/a.ts", "web/a.ts"},
		{"execroot of another workspace", "/x/execroot/shop/web/a.ts", "web/a.ts"},
		{"file uri into execroot", "file:///x/execroot/_main/svc/My%20File.py", "svc/My File.py"},
		{"copy in the output tree", "/p/sandbox/12/execroot/_main/bazel-out/darwin_arm64-fastbuild/bin/frontend/src/a.ts", "frontend/src/a.ts"},
		{"output tree without execroot", "bazel-out/k8-fastbuild/bin/frontend/a.ts:31: boom", "frontend/a.ts:31: boom"},
		{"path with a line in a note", "First: /x/execroot/_main/web/a.ts:3: Parsing error", "First: web/a.ts:3: Parsing error"},
		{"several paths in a text", "in '/x/execroot/_main/a/B.java' and /y/execroot/_main/c/D.java", "in 'a/B.java' and c/D.java"},
		{"working directory", filepath.Join(cwd, "pkg", "a.go") + ":4: boom", "pkg/a.go:4: boom"},
		{"text without paths", "expected expression, found `;`", "expected expression, found `;`"},
		{"bad escape stays", "file:///ws/100%/a.ts", "/ws/100%/a.ts"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, WorkspacePath(tc.input))
		})
	}
}

func TestNotesNeverCarryTemporaryPaths(t *testing.T) {
	failed := Failed("boom at /x/execroot/_main/a/b.go:1")
	degraded := Degraded("file:///x/execroot/_main/a/b.go:1")

	assert.Equal(t, "boom at a/b.go:1", failed.ToolExecutionNotifications[0].Message.Text)
	assert.Equal(t, "a/b.go:1", degraded.ToolExecutionNotifications[0].Message.Text)
}

func TestWriteFailedReasonNeverCarriesTemporaryPaths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.sarif")

	require.NoError(t, WriteFailed(path, "tool", "failed in /x/execroot/_main/a/b.go"))

	run := readRun(t, path)
	note := run["invocations"].([]any)[0].(map[string]any)["toolExecutionNotifications"].([]any)[0].(map[string]any)
	assert.Equal(t, "failed in a/b.go", note["message"].(map[string]any)["text"])
}
