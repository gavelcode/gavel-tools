package wrapper

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
)

const (
	workerFlag      = "--persistent_worker"
	workerDirPrefix = workerDirPattern + "*"
)

type workerRequest struct {
	Arguments []string      `json:"arguments"`
	Inputs    []workerInput `json:"inputs"`
	RequestID int           `json:"requestId"`
	Cancel    bool          `json:"cancel"`
}

type workerInput struct {
	Path string `json:"path"`
}

type workerResponse struct {
	ExitCode  int    `json:"exitCode"`
	Output    string `json:"output"`
	RequestID int    `json:"requestId"`
}

func runWorker() int {
	execRoot, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve exec root: %v\n", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := serveWorker(ctx, os.Stdin, os.Stdout, execRoot); err != nil {
		fmt.Fprintf(os.Stderr, "serve worker: %v\n", err)
		return 1
	}
	return 0
}

// worker holds what every request shares. golangci-lint's cache key contains
// the absolute path of each source file, so the cache only pays off when all
// requests run under one stable root; that root is built from declared inputs
// only, keeping the analyzer as blind as a sandbox would.
type worker struct {
	execRoot  string
	directory string
	rootDir   string
	launcher  string
	lock      *os.File
	linker    *inputLinker
	stdout    io.Writer
	writeMu   sync.Mutex
}

func serveWorker(ctx context.Context, stdin io.Reader, stdout io.Writer, execRoot string) (err error) {
	served, err := newWorker(execRoot, stdout)
	if err != nil {
		return err
	}
	defer func() {
		if removeErr := os.RemoveAll(served.directory); removeErr != nil && err == nil {
			err = fmt.Errorf("remove worker dir: %w", removeErr)
		}
		_ = served.lock.Close()
	}()
	swept := make(chan struct{})
	go func() {
		defer close(swept)
		sweepStale(ctx, os.TempDir(), filepath.Base(served.directory))
	}()
	defer func() { <-swept }()

	lines := readLines(stdin)
	var inFlight sync.WaitGroup
	defer inFlight.Wait()
	for {
		select {
		case <-ctx.Done():
			return nil
		case line, open := <-lines:
			if !open {
				return nil
			}
			served.dispatch(ctx, line, &inFlight)
		}
	}
}

func newWorker(execRoot string, stdout io.Writer) (*worker, error) {
	directory, err := os.MkdirTemp("", workerDirPrefix)
	if err != nil {
		return nil, fmt.Errorf("create worker dir: %w", err)
	}
	lockHandle, err := acquireLock(directory)
	if err != nil {
		_ = os.RemoveAll(directory)
		return nil, err
	}
	prepared, err := prepareWorker(directory, execRoot, stdout)
	if err != nil {
		_ = lockHandle.Close()
		_ = os.RemoveAll(directory)
		return nil, err
	}
	prepared.lock = lockHandle
	return prepared, nil
}

// prepareWorker resolves symlinks in the worker dir because macOS temp dirs live behind
// /var, and the worker's path must be the same string golangci-lint sees.
func prepareWorker(directory, execRoot string, stdout io.Writer) (*worker, error) {
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return nil, fmt.Errorf("resolve worker dir: %w", err)
	}
	rootDir := filepath.Join(resolved, "root")
	if err := os.Mkdir(rootDir, dirPermission); err != nil {
		return nil, fmt.Errorf("create worker root: %w", err)
	}
	launcher, err := linkSelfAs(resolved, DriverLauncherName)
	if err != nil {
		return nil, fmt.Errorf("create packages driver launcher: %w", err)
	}
	return &worker{
		execRoot:  execRoot,
		directory: resolved,
		rootDir:   rootDir,
		launcher:  launcher,
		linker:    newInputLinker(execRoot, rootDir),
		stdout:    stdout,
	}, nil
}

func readLines(stdin io.Reader) <-chan []byte {
	lines := make(chan []byte)
	go func() {
		defer close(lines)
		reader := bufio.NewReader(stdin)
		for {
			line, err := reader.ReadBytes('\n')
			if len(bytes.TrimSpace(line)) > 0 {
				lines <- line
			}
			if err != nil {
				return
			}
		}
	}()
	return lines
}

func (w *worker) dispatch(ctx context.Context, line []byte, inFlight *sync.WaitGroup) {
	var request workerRequest
	if err := json.Unmarshal(line, &request); err != nil {
		fmt.Fprintf(os.Stderr, "ignoring malformed worker request: %v\n", err)
		return
	}
	if request.Cancel {
		return
	}
	inFlight.Add(1)
	go func() {
		defer inFlight.Done()
		w.respond(w.handle(ctx, request))
	}()
}

func (w *worker) respond(response workerResponse) {
	encoded, _ := json.Marshal(response)
	w.writeMu.Lock()
	defer w.writeMu.Unlock()
	if _, err := w.stdout.Write(append(encoded, '\n')); err != nil {
		fmt.Fprintf(os.Stderr, "write worker response: %v\n", err)
	}
}

func (w *worker) handle(ctx context.Context, request workerRequest) workerResponse {
	var output bytes.Buffer
	code := w.execute(ctx, request, &output)
	return workerResponse{ExitCode: code, Output: output.String(), RequestID: request.RequestID}
}

func (w *worker) execute(ctx context.Context, request workerRequest, output io.Writer) int {
	arguments, err := expandParamFile(request.Arguments, w.execRoot)
	if err != nil {
		return failRequest(output, exitUsageError, err)
	}
	lintOpts, err := parseOptions(arguments, flag.ContinueOnError, io.Discard)
	if err != nil {
		return failRequest(output, exitUsageError, err)
	}
	paths := make([]string, len(request.Inputs))
	for i, input := range request.Inputs {
		paths[i] = input.Path
	}
	if err := w.prepareInputs(paths); err != nil {
		return failRequest(output, 1, err)
	}
	if lintOpts.driver == "" {
		lintOpts.driver = w.launcher
	}
	if err := lint(lintOpts, w.environment(ctx, lintOpts, paths, output)); err != nil {
		return failRequest(output, 1, fmt.Errorf("run golangci-lint: %w", err))
	}
	return 0
}

func (w *worker) prepareInputs(paths []string) error {
	var linkable []string
	for _, inputPath := range paths {
		if isConfigFile(inputPath) {
			if err := w.copyConfig(); err != nil {
				return fmt.Errorf("copy config: %w", err)
			}
			continue
		}
		linkable = append(linkable, inputPath)
	}
	if err := w.linker.link(linkable); err != nil {
		return fmt.Errorf("link inputs: %w", err)
	}
	return nil
}

// copyConfig materialises the config as a regular file: golangci-lint resolves
// a symlinked config to its real location and makes every SARIF URI relative to
// that directory instead of the working directory.
func (w *worker) copyConfig() error {
	content, err := os.ReadFile(filepath.Join(w.execRoot, configFileName))
	if err != nil {
		return err
	}
	staged, err := os.CreateTemp(w.rootDir, configFileName+".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(staged.Name()) }()
	if _, err := staged.Write(content); err != nil {
		_ = staged.Close()
		return err
	}
	if err := staged.Close(); err != nil {
		return err
	}
	return os.Rename(staged.Name(), filepath.Join(w.rootDir, configFileName))
}

func failRequest(output io.Writer, code int, err error) int {
	_, _ = fmt.Fprintln(output, err)
	return code
}

// environment gives library and test runs separate lint caches: with one shared
// cache, a go_test run would report findings on non-test files that its
// go_library run had cached, making a target's SARIF depend on execution order.
func (w *worker) environment(ctx context.Context, lintOpts lintOptions, inputPaths []string, output io.Writer) environment {
	lintCache := "lint-tests"
	if lintOpts.skipTests {
		lintCache = "lint-library"
	}
	configArg := "--no-config"
	if slices.ContainsFunc(inputPaths, isConfigFile) {
		configArg = "--config=" + configFileName
	}
	return environment{
		ctx:       ctx,
		caches:    cacheDirs{home: w.directory, goCache: filepath.Join(w.directory, "build"), lint: filepath.Join(w.directory, lintCache)},
		execRoot:  w.execRoot,
		workDir:   w.rootDir,
		configArg: configArg,
		stdout:    output,
		stderr:    output,
	}
}

func isConfigFile(inputPath string) bool {
	return filepath.Clean(inputPath) == configFileName
}

// inputLinker mirrors declared inputs into rootDir as symlinks to the exec root.
// Directory inputs (tree artifacts) are linked as one.
type inputLinker struct {
	execRoot string
	rootDir  string
	mu       sync.Mutex
	linked   map[string]struct{}
	made     map[string]struct{}
}

func newInputLinker(execRoot, rootDir string) *inputLinker {
	return &inputLinker{execRoot: execRoot, rootDir: rootDir, linked: map[string]struct{}{}, made: map[string]struct{}{}}
}

func (l *inputLinker) link(paths []string) error {
	for _, inputPath := range paths {
		if err := l.linkOne(inputPath); err != nil {
			return err
		}
	}
	return nil
}

func (l *inputLinker) linkOne(inputPath string) error {
	if filepath.IsAbs(inputPath) {
		return nil
	}
	clean := filepath.Clean(inputPath)
	if clean == "." {
		return nil
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("input %q escapes the exec root", inputPath)
	}
	if l.isLinked(clean) {
		return nil
	}
	link := filepath.Join(l.rootDir, clean)
	if err := l.ensureDir(filepath.Dir(link)); err != nil {
		return err
	}
	if err := os.Symlink(filepath.Join(l.execRoot, clean), link); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("link %s: %w", clean, err)
	}
	l.markLinked(clean)
	return nil
}

func (l *inputLinker) isLinked(inputPath string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, ok := l.linked[inputPath]
	return ok
}

func (l *inputLinker) markLinked(inputPath string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.linked[inputPath] = struct{}{}
}

func (l *inputLinker) ensureDir(directory string) error {
	l.mu.Lock()
	_, ok := l.made[directory]
	l.mu.Unlock()
	if ok {
		return nil
	}
	if err := os.MkdirAll(directory, dirPermission); err != nil {
		return fmt.Errorf("create input dir: %w", err)
	}
	l.mu.Lock()
	l.made[directory] = struct{}{}
	l.mu.Unlock()
	return nil
}
