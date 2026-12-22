package wrapper

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fakeRecordingLint = `#!/bin/sh
for a in "$@"; do case "$a" in --output.sarif.path=*) o="${a#--output.sarif.path=}";; esac; done
printf '{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[]}]}' > "$o"
echo "tool stdout for $1 $2"
echo "tool stderr for $1 $2" >&2
{
  echo "cwd=$PWD"
  echo "cache=$GOLANGCI_LINT_CACHE"
  echo "goroot=$GOROOT"
  echo "driver=$GOPACKAGESDRIVER"
  echo "manifest=$GAVEL_PKG_JSON_MANIFEST"
  echo "args=$*"
  [ -e go.mod ] && echo "sees go.mod"
  [ -e declared.txt ] && echo "sees declared.txt"
  [ -e .golangci.yml ] && echo "sees .golangci.yml"
  [ -L .golangci.yml ] && echo "config is a symlink"
  [ -e .golangci.yml ] && echo "config=$(cat .golangci.yml)"
  echo "--"
} >> "$RECORD"
`

type workerHarness struct {
	t        *testing.T
	execRoot string
	record   string
	lint     string
	stdin    *io.PipeWriter
	stdout   *bufio.Reader
	raw      *strings.Builder
	done     chan error
}

func newWorkerHarness(t *testing.T, script string) *workerHarness {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	record := filepath.Join(t.TempDir(), "record.txt")
	script = strings.Replace(script, `"$RECORD"`, `"`+record+`"`, 1)
	script = strings.ReplaceAll(script, "$RECORD", record)
	execRoot, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	lint := filepath.Join(execRoot, "tools", "golangci-lint")
	require.NoError(t, os.MkdirAll(filepath.Dir(lint), 0o755))
	require.NoError(t, os.WriteFile(lint, []byte(script), 0o755))

	inRead, inWrite := io.Pipe()
	outRead, outWrite := io.Pipe()
	h := &workerHarness{t: t, execRoot: execRoot, record: record, lint: "tools/golangci-lint",
		stdin: inWrite, raw: &strings.Builder{}, done: make(chan error, 1)}
	h.stdout = bufio.NewReader(io.TeeReader(outRead, h.raw))
	go func() {
		err := serveWorker(context.Background(), inRead, outWrite, execRoot)
		_ = outWrite.Close()
		h.done <- err
	}()
	return h
}

func (h *workerHarness) writeFile(rel, content string) {
	h.t.Helper()
	path := filepath.Join(h.execRoot, rel)
	require.NoError(h.t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(h.t, os.WriteFile(path, []byte(content), 0o644))
}

func (h *workerHarness) send(request map[string]any) {
	h.t.Helper()
	line, err := json.Marshal(request)
	require.NoError(h.t, err)
	_, err = h.stdin.Write(append(line, '\n'))
	require.NoError(h.t, err)
}

func (h *workerHarness) receive() workerResponse {
	h.t.Helper()
	type result struct {
		line string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		line, err := h.stdout.ReadString('\n')
		ch <- result{line, err}
	}()
	select {
	case r := <-ch:
		require.NoError(h.t, r.err)
		var response workerResponse
		require.NoError(h.t, json.Unmarshal([]byte(r.line), &response), "stdout line must be JSON: %q", r.line)
		return response
	case <-time.After(20 * time.Second):
		h.t.Fatal("timed out waiting for a worker response")
		return workerResponse{}
	}
}

func (h *workerHarness) finish() error {
	h.t.Helper()
	require.NoError(h.t, h.stdin.Close())
	select {
	case err := <-h.done:
		return err
	case <-time.After(20 * time.Second):
		h.t.Fatal("worker did not exit at EOF")
		return nil
	}
}

func (h *workerHarness) lintArgs(pkg, out string, extra ...string) []string {
	return append([]string{
		"--golangci-lint", h.lint,
		"--manifest", "bazel-out/m/" + pkg + ".manifest",
		"--go", "external/sdk/bin/go",
		"--stdlib-pkg-dir", "external/sdk/pkg/linux_amd64",
		"--package", pkg,
		"--out", out,
	}, extra...)
}

func (h *workerHarness) records() []map[string]string {
	h.t.Helper()
	data, err := os.ReadFile(h.record)
	require.NoError(h.t, err)
	var all []map[string]string
	for _, block := range strings.Split(strings.TrimSpace(string(data)), "--\n") {
		entry := map[string]string{}
		for _, line := range strings.Split(strings.TrimSpace(block), "\n") {
			if key, value, ok := strings.Cut(line, "="); ok {
				entry[key] = value
			} else if line != "" {
				entry[line] = "true"
			}
		}
		if len(entry) > 0 {
			all = append(all, entry)
		}
	}
	return all
}

func inputs(paths ...string) []map[string]string {
	result := make([]map[string]string, len(paths))
	for i, path := range paths {
		result[i] = map[string]string{"path": path, "digest": "AAAA"}
	}
	return result
}

func TestServeWorker_ConcurrentRequestsAnsweredWithOwnRequestID(t *testing.T) {
	barrier := t.TempDir()
	script := fakeRecordingLint + fmt.Sprintf(`touch %[1]s/$$
i=0
while [ "$(ls %[1]s | wc -l)" -lt 2 ]; do i=$((i+1)); [ $i -gt 200 ] && exit 3; sleep 0.05; done
`, barrier)
	h := newWorkerHarness(t, script)
	h.writeFile("pkg/a/a.go", "package a")
	h.writeFile("pkg/b/b.go", "package b")

	h.send(map[string]any{"requestId": 7, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go")})
	h.send(map[string]any{"requestId": 9, "arguments": h.lintArgs("pkg/b", "out/b.sarif"), "inputs": inputs("pkg/b/b.go")})
	first, second := h.receive(), h.receive()

	assert.ElementsMatch(t, []int{7, 9}, []int{first.RequestID, second.RequestID})
	assert.Equal(t, 0, first.ExitCode, first.Output)
	assert.Equal(t, 0, second.ExitCode, second.Output)
	require.NoError(t, h.finish())
	for _, out := range []string{"out/a.sarif", "out/b.sarif"} {
		data, err := os.ReadFile(filepath.Join(h.execRoot, out))
		require.NoError(t, err)
		assert.Contains(t, string(data), `"executionSuccessful": true`)
	}
}

func TestServeWorker_ToolOutputIsReturnedAndStdoutStaysJSON(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)
	h.writeFile("pkg/a/a.go", "package a")

	h.send(map[string]any{"requestId": 1, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go")})
	response := h.receive()
	require.NoError(t, h.finish())

	assert.Contains(t, response.Output, "tool stdout for run ./pkg/a")
	assert.Contains(t, response.Output, "tool stderr for run ./pkg/a")
	for _, line := range strings.Split(strings.TrimSpace(h.raw.String()), "\n") {
		assert.True(t, json.Valid([]byte(line)), "non-JSON line on stdout: %q", line)
	}
}

func TestServeWorker_SameCacheAndWorkDirAcrossRequests(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)
	h.writeFile("pkg/a/a.go", "package a")
	h.writeFile("pkg/b/b.go", "package b")

	h.send(map[string]any{"requestId": 1, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go")})
	h.receive()
	h.send(map[string]any{"requestId": 2, "arguments": h.lintArgs("pkg/b", "out/b.sarif"), "inputs": inputs("pkg/b/b.go")})
	h.receive()
	require.NoError(t, h.finish())

	records := h.records()
	require.Len(t, records, 2)
	assert.Equal(t, records[0]["cache"], records[1]["cache"])
	assert.Equal(t, records[0]["cwd"], records[1]["cwd"])
	assert.Equal(t, records[0]["goroot"], records[1]["goroot"])
	assert.Equal(t, records[0]["driver"], records[1]["driver"])
	assert.NotEqual(t, h.execRoot, records[0]["cwd"])
	assert.True(t, filepath.IsAbs(records[0]["cwd"]))
}

func TestServeWorker_LibraryAndTestRunsUseDifferentCaches(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)
	h.writeFile("pkg/a/a.go", "package a")

	h.send(map[string]any{"requestId": 1, "arguments": h.lintArgs("pkg/a", "out/lib.sarif", "--skip-tests"), "inputs": inputs("pkg/a/a.go")})
	h.receive()
	h.send(map[string]any{"requestId": 2, "arguments": h.lintArgs("pkg/a", "out/test.sarif"), "inputs": inputs("pkg/a/a.go")})
	h.receive()
	h.send(map[string]any{"requestId": 3, "arguments": h.lintArgs("pkg/a", "out/lib2.sarif", "--skip-tests"), "inputs": inputs("pkg/a/a.go")})
	h.receive()
	require.NoError(t, h.finish())

	records := h.records()
	require.Len(t, records, 3)
	assert.NotEqual(t, records[0]["cache"], records[1]["cache"])
	assert.Equal(t, records[0]["cache"], records[2]["cache"])
}

func TestServeWorker_OnlyDeclaredInputsAreVisible(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)
	h.writeFile("pkg/a/a.go", "package a")
	h.writeFile("go.mod", "module x")
	h.writeFile(".golangci.yml", "linters:")
	h.writeFile("declared.txt", "yes")

	h.send(map[string]any{"requestId": 1, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go", "declared.txt")})
	response := h.receive()
	require.NoError(t, h.finish())

	assert.Equal(t, 0, response.ExitCode, response.Output)
	record := h.records()[0]
	assert.Contains(t, record, "sees declared.txt")
	assert.NotContains(t, record, "sees go.mod")
	assert.NotContains(t, record, "sees .golangci.yml")
	assert.Contains(t, record["args"], "--no-config")
	assert.NotContains(t, record["args"], "--config=")
}

func TestServeWorker_DeclaredConfigIsUsed(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)
	h.writeFile("pkg/a/a.go", "package a")
	h.writeFile(".golangci.yml", "linters:")

	h.send(map[string]any{"requestId": 1, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go", ".golangci.yml")})
	h.receive()
	require.NoError(t, h.finish())

	record := h.records()[0]
	assert.Contains(t, record, "sees .golangci.yml")
	assert.NotContains(t, record, "config is a symlink", "a symlinked config makes SARIF URIs relative to the real directory")
	assert.Contains(t, record["args"], "--config=.golangci.yml")
	assert.NotContains(t, record["args"], "--no-config")
}

func TestServeWorker_ConfigChangesBetweenRequestsAreSeen(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)
	h.writeFile("pkg/a/a.go", "package a")
	request := func(id int) {
		h.send(map[string]any{"requestId": id, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go", ".golangci.yml")})
		h.receive()
	}

	h.writeFile(".golangci.yml", "first")
	request(1)
	h.writeFile(".golangci.yml", "second")
	request(2)
	require.NoError(t, h.finish())

	records := h.records()
	assert.Equal(t, "first", records[0]["config"])
	assert.Equal(t, "second", records[1]["config"])
}

func TestServeWorker_DirectoryInputIsLinkedAsOne(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint+"ls external/sdk/pkg/linux_amd64 >> $RECORD\n")
	h.writeFile("external/sdk/pkg/linux_amd64/fmt.a", "x")

	h.send(map[string]any{"requestId": 1, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("external/sdk/pkg")})
	response := h.receive()
	require.NoError(t, h.finish())

	assert.Equal(t, 0, response.ExitCode, response.Output)
	data, err := os.ReadFile(h.record)
	require.NoError(t, err)
	assert.Contains(t, string(data), "fmt.a")
}

func TestServeWorker_ResolvesToolPathsUnderTheWorkDir(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)

	h.send(map[string]any{"requestId": 1, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs()})
	h.receive()
	require.NoError(t, h.finish())

	record := h.records()[0]
	assert.Equal(t, filepath.Join(record["cwd"], "external/sdk"), record["goroot"])
	assert.Equal(t, filepath.Join(record["cwd"], "bazel-out/m/pkg/a.manifest"), record["manifest"])
}

func TestServeWorker_FailingToolStillYieldsFailedSarifAndExitZero(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint+"exit 1\n")
	h.writeFile("pkg/a/a.go", "package a")

	h.send(map[string]any{"requestId": 1, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go")})
	response := h.receive()
	require.NoError(t, h.finish())

	assert.Equal(t, 0, response.ExitCode, response.Output)
	data, err := os.ReadFile(filepath.Join(h.execRoot, "out/a.sarif"))
	require.NoError(t, err)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestServeWorker_MalformedRequestsDoNotKillTheWorker(t *testing.T) {
	cases := []struct {
		name      string
		arguments []string
	}{
		{"unknown flag", []string{"--no-such-flag"}},
		{"missing package", []string{"--out", "out/a.sarif"}},
		{"missing out", []string{"--package", "pkg/a"}},
		{"dangling paramfile", []string{"@missing.params"}},
		{"no arguments", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newWorkerHarness(t, fakeRecordingLint)
			h.writeFile("pkg/a/a.go", "package a")

			h.send(map[string]any{"requestId": 4, "arguments": tc.arguments, "inputs": inputs()})
			bad := h.receive()
			h.send(map[string]any{"requestId": 5, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go")})
			good := h.receive()

			assert.Equal(t, 4, bad.RequestID)
			assert.NotZero(t, bad.ExitCode)
			assert.NotEmpty(t, bad.Output)
			assert.Equal(t, 5, good.RequestID)
			assert.Equal(t, 0, good.ExitCode, good.Output)
			require.NoError(t, h.finish())
		})
	}
}

func TestServeWorker_ExpandsParamFileArguments(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)
	h.writeFile("pkg/a/a.go", "package a")
	h.writeFile("bazel-out/a.params", strings.Join(h.lintArgs("pkg/a", "out/a.sarif"), "\n")+"\n")

	h.send(map[string]any{"requestId": 1, "arguments": []string{"@bazel-out/a.params"}, "inputs": inputs("pkg/a/a.go", "bazel-out/a.params")})
	response := h.receive()
	require.NoError(t, h.finish())

	assert.Equal(t, 0, response.ExitCode, response.Output)
	assert.FileExists(t, filepath.Join(h.execRoot, "out/a.sarif"))
}

func TestServeWorker_ToleratesCancelUnknownFieldsAndMalformedLines(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)
	h.writeFile("pkg/a/a.go", "package a")

	_, err := h.stdin.Write([]byte("this is not json\n"))
	require.NoError(t, err)
	h.send(map[string]any{"requestId": 1, "cancel": true})
	h.send(map[string]any{"requestId": 2, "futureField": []int{1}, "sandboxDir": "", "verbosity": 1,
		"arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go")})
	response := h.receive()
	require.NoError(t, h.finish())

	assert.Equal(t, 2, response.RequestID)
	assert.Equal(t, 0, response.ExitCode, response.Output)
	assert.Equal(t, 1, strings.Count(strings.TrimSpace(h.raw.String()), "\n")+1, "cancel and garbage must not be answered")
}

func TestServeWorker_RemovesItsTempDirAtEOF(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)
	h.writeFile("pkg/a/a.go", "package a")
	h.send(map[string]any{"requestId": 1, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go")})
	h.receive()
	tmp := os.Getenv("TMPDIR")
	entries, err := os.ReadDir(tmp)
	require.NoError(t, err)
	require.NotEmpty(t, entries, "worker temp dir should exist while serving")

	require.NoError(t, h.finish())

	entries, err = os.ReadDir(tmp)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestServeWorker_WaitsForInFlightRequestsAtEOF(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint+"sleep 0.5\n")
	h.writeFile("pkg/a/a.go", "package a")

	h.send(map[string]any{"requestId": 1, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": inputs("pkg/a/a.go")})
	require.NoError(t, h.stdin.Close())
	response := h.receive()

	assert.Equal(t, 1, response.RequestID)
	select {
	case err := <-h.done:
		require.NoError(t, err)
	case <-time.After(20 * time.Second):
		t.Fatal("worker did not exit")
	}
}

func TestServeWorker_ContextCancelRemovesTempDir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	ctx, cancel := context.WithCancel(context.Background())
	inRead, inWrite := io.Pipe()
	defer func() { _ = inWrite.Close() }()
	var out strings.Builder
	var mu sync.Mutex
	done := make(chan error, 1)
	go func() { done <- serveWorker(ctx, inRead, &lockedWriter{&mu, &out}, t.TempDir()) }()
	time.Sleep(200 * time.Millisecond)

	cancel()

	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("worker did not stop on cancel")
	}
	entries, err := os.ReadDir(tmp)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func TestInputLinker_LinksOnceAndToleratesExisting(t *testing.T) {
	execRoot := t.TempDir()
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(execRoot, "f.txt"), []byte("x"), 0o644))
	linker := newInputLinker(execRoot, root)

	require.NoError(t, linker.link([]string{"f.txt", "f.txt"}))
	second := newInputLinker(execRoot, root)

	require.NoError(t, second.link([]string{"f.txt"}))
	target, err := os.Readlink(filepath.Join(root, "f.txt"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(execRoot, "f.txt"), target)
}

func TestInputLinker_ConcurrentLinkingIsRaceFree(t *testing.T) {
	execRoot := t.TempDir()
	root := t.TempDir()
	var paths []string
	for i := 0; i < 200; i++ {
		rel := fmt.Sprintf("d%d/f%d.txt", i%10, i)
		require.NoError(t, os.MkdirAll(filepath.Join(execRoot, filepath.Dir(rel)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(execRoot, rel), nil, 0o644))
		paths = append(paths, rel)
	}
	linker := newInputLinker(execRoot, root)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- linker.link(paths)
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	for _, rel := range paths {
		assert.FileExists(t, filepath.Join(root, rel))
	}
}

func TestInputLinker_AbsolutePathsAreUsedAsIs(t *testing.T) {
	root := t.TempDir()
	linker := newInputLinker(t.TempDir(), root)

	require.NoError(t, linker.link([]string{"/definitely/absolute"}))

	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestInputLinker_RejectsEscapingPaths(t *testing.T) {
	linker := newInputLinker(t.TempDir(), t.TempDir())

	err := linker.link([]string{"../outside"})

	require.Error(t, err)
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestServeWorker_UndeclarableInputsFailTheRequestOnly(t *testing.T) {
	cases := []struct {
		name   string
		inputs []map[string]string
	}{
		{"input escaping the exec root", inputs("../outside")},
		{"declared config missing from the exec root", inputs(".golangci.yml")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newWorkerHarness(t, fakeRecordingLint)

			h.send(map[string]any{"requestId": 3, "arguments": h.lintArgs("pkg/a", "out/a.sarif"), "inputs": tc.inputs})
			response := h.receive()
			require.NoError(t, h.finish())

			assert.Equal(t, 1, response.ExitCode)
			assert.NotEmpty(t, response.Output)
		})
	}
}

func TestServeWorker_RunFailureIsReportedInOutput(t *testing.T) {
	h := newWorkerHarness(t, fakeRecordingLint)
	args := h.lintArgs("pkg/a", "out/a.sarif")
	args[1] = "tools/missing-golangci-lint"

	h.send(map[string]any{"requestId": 3, "arguments": args, "inputs": inputs()})
	response := h.receive()
	require.NoError(t, h.finish())

	assert.Equal(t, 0, response.ExitCode, "a tool that cannot start still yields a failed SARIF")
	data, err := os.ReadFile(filepath.Join(h.execRoot, "out/a.sarif"))
	require.NoError(t, err)
	assert.Contains(t, string(data), `"executionSuccessful": false`)
}

func TestWorkerRespond_SurvivesWriteFailure(t *testing.T) {
	instance := &worker{stdout: failingWriter{}}

	assert.NotPanics(t, func() { instance.respond(workerResponse{RequestID: 1}) })
}

func TestPrepareWorker_FailsWhenDirMissing(t *testing.T) {
	_, err := prepareWorker(filepath.Join(t.TempDir(), "missing"), t.TempDir(), io.Discard)

	require.Error(t, err)
}

func TestNewWorker_FailsWhenTempDirUnavailable(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))

	_, err := newWorker(t.TempDir(), io.Discard)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create worker dir")
}

func TestServeWorker_FailsWhenTempDirUnavailable(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))

	err := serveWorker(context.Background(), strings.NewReader(""), io.Discard, t.TempDir())

	require.Error(t, err)
}

func TestInputLinker_IgnoresCurrentDirAndReportsFilesystemErrors(t *testing.T) {
	notADir := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(notADir, nil, 0o644))
	linker := newInputLinker(t.TempDir(), notADir)

	require.NoError(t, linker.link([]string{"."}))
	err := linker.link([]string{"a/b.txt"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "create input dir")
}

func TestInputLinker_ReportsSymlinkFailures(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.Chmod(root, 0o500))
	t.Cleanup(func() { _ = os.Chmod(root, 0o700) })
	linker := newInputLinker(t.TempDir(), root)

	err := linker.link([]string{"f.txt"})

	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), "link f.txt")
}

func TestMain_PersistentWorkerServesStdinUntilEOF(t *testing.T) {
	lint := writeFakeScript(t, "golangci-lint", 0)
	dir := t.TempDir()
	request, err := json.Marshal(map[string]any{
		"requestId": 11,
		"arguments": []string{"--golangci-lint", lint, "--package", "pkg", "--out", filepath.Join(dir, "out.sarif")},
	})
	require.NoError(t, err)
	stdin, err := os.CreateTemp(dir, "stdin")
	require.NoError(t, err)
	_, err = stdin.WriteString(string(request) + "\n")
	require.NoError(t, err)
	_, err = stdin.Seek(0, io.SeekStart)
	require.NoError(t, err)
	stdout, err := os.CreateTemp(dir, "stdout")
	require.NoError(t, err)
	realStdin, realStdout := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = stdin, stdout
	t.Cleanup(func() { os.Stdin, os.Stdout = realStdin, realStdout })

	code := Main([]string{"--persistent_worker"})

	os.Stdin, os.Stdout = realStdin, realStdout
	assert.Equal(t, 0, code)
	written, err := os.ReadFile(stdout.Name())
	require.NoError(t, err)
	var response workerResponse
	require.NoError(t, json.Unmarshal(written, &response), string(written))
	assert.Equal(t, 11, response.RequestID)
	assert.Equal(t, 0, response.ExitCode, response.Output)
}

func TestServeWorker_InterruptedRunIsNotReportedAsSuccess(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	execRoot, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	started := filepath.Join(execRoot, "started")
	lint := filepath.Join(execRoot, "golangci-lint")
	script := "#!/bin/sh\ntouch " + started + "\nexec sleep 30\n"
	require.NoError(t, os.WriteFile(lint, []byte(script), 0o755))
	ctx, cancel := context.WithCancel(context.Background())
	inRead, inWrite := io.Pipe()
	outRead, outWrite := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- serveWorker(ctx, inRead, outWrite, execRoot)
		_ = outWrite.Close()
	}()
	line, err := json.Marshal(map[string]any{"requestId": 1,
		"arguments": []string{"--golangci-lint", "golangci-lint", "--package", "pkg", "--out", "out/a.sarif"}})
	require.NoError(t, err)
	_, err = inWrite.Write(append(line, '\n'))
	require.NoError(t, err)
	require.Eventually(t, func() bool { _, statErr := os.Stat(started); return statErr == nil }, 20*time.Second, 20*time.Millisecond)

	cancel()

	var response workerResponse
	if scanned := bufio.NewReader(outRead); true {
		raw, readErr := scanned.ReadString('\n')
		require.NoError(t, readErr)
		require.NoError(t, json.Unmarshal([]byte(raw), &response))
	}
	assert.NotZero(t, response.ExitCode, response.Output)
	assert.NoFileExists(t, filepath.Join(execRoot, "out/a.sarif"))
	require.NoError(t, <-done)
	_ = inWrite.Close()
}

func makeWorkerDir(t *testing.T, tempRoot, name string, withLock bool) string {
	t.Helper()
	directory := filepath.Join(tempRoot, name)
	require.NoError(t, os.MkdirAll(filepath.Join(directory, "root", "x"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(directory, "payload"), []byte("data"), 0o644))
	if withLock {
		require.NoError(t, os.WriteFile(filepath.Join(directory, lockFileName), nil, 0o600))
	}
	return directory
}

func TestSweepStale(t *testing.T) {
	tests := []struct {
		name     string
		withLock bool
		hold     bool
		dirName  string
		survives bool
	}{
		{"unlocked dir is removed", true, false, "gavel-golangci-worker-1", false},
		{"locked dir survives", true, true, "gavel-golangci-worker-2", true},
		{"dir without lock file survives", false, false, "gavel-golangci-worker-3", true},
		{"own dir survives", true, false, "gavel-golangci-worker-own", true},
		{"unrelated dir survives", true, false, "something-else", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tempRoot := t.TempDir()
			directory := makeWorkerDir(t, tempRoot, tc.dirName, tc.withLock)
			if tc.hold {
				held, err := acquireLock(directory)
				require.NoError(t, err)
				t.Cleanup(func() { _ = held.Close() })
			}

			sweepStale(context.Background(), tempRoot, "gavel-golangci-worker-own")

			_, err := os.Stat(directory)
			assert.Equal(t, tc.survives, err == nil)
		})
	}
}

func TestAcquireLock_IsExclusiveAndLeavesNoTempName(t *testing.T) {
	directory := t.TempDir()

	first, err := acquireLock(directory)
	require.NoError(t, err)
	defer func() { _ = first.Close() }()
	probe, err := os.Open(filepath.Join(directory, lockFileName))
	require.NoError(t, err)
	defer func() { _ = probe.Close() }()

	assert.ErrorIs(t, syscall.Flock(int(probe.Fd()), syscall.LOCK_EX|syscall.LOCK_NB), syscall.EWOULDBLOCK)
	entries, err := os.ReadDir(directory)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestSweepStale_ConcurrentSweepsAreHarmless(t *testing.T) {
	tempRoot := t.TempDir()
	stale := makeWorkerDir(t, tempRoot, "gavel-golangci-worker-9", true)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sweepStale(context.Background(), tempRoot, "gavel-golangci-worker-own")
		}()
	}
	wg.Wait()

	assert.NoDirExists(t, stale)
}

func TestServeWorker_SweepsStaleDirsButNotLiveWorkers(t *testing.T) {
	tempRoot := t.TempDir()
	t.Setenv("TMPDIR", tempRoot)
	stale := makeWorkerDir(t, tempRoot, "gavel-golangci-worker-dead", true)
	live, liveWrite := io.Pipe()
	liveDone := make(chan error, 1)
	go func() { liveDone <- serveWorker(context.Background(), live, io.Discard, t.TempDir()) }()
	require.Eventually(t, func() bool { _, err := os.Stat(stale); return err != nil }, 20*time.Second, 10*time.Millisecond)

	require.NoError(t, serveWorker(context.Background(), strings.NewReader(""), io.Discard, t.TempDir()))

	entries, err := os.ReadDir(tempRoot)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "the live worker's dir must survive a second worker's sweep")
	require.NoError(t, liveWrite.Close())
	require.NoError(t, <-liveDone)
	entries, err = os.ReadDir(tempRoot)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestServeWorker_ConcurrentStartsBothWork(t *testing.T) {
	tempRoot := t.TempDir()
	t.Setenv("TMPDIR", tempRoot)
	makeWorkerDir(t, tempRoot, "gavel-golangci-worker-dead", true)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { errs <- serveWorker(context.Background(), strings.NewReader(""), io.Discard, t.TempDir()) }()
	}

	require.NoError(t, <-errs)
	require.NoError(t, <-errs)
	entries, err := os.ReadDir(tempRoot)
	require.NoError(t, err)
	assert.Empty(t, entries)
}
