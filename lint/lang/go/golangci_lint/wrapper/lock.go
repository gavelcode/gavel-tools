package wrapper

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	lockFileName     = ".lock"
	lockStagingName  = ".lock.staging"
	lockFilePerm     = 0o600
	workerDirPattern = "gavel-golangci-worker-"
)

// acquireLock takes an exclusive flock on a file in directory and keeps it for
// as long as the returned file stays open. The kernel drops it when the process
// dies, even by SIGKILL, which is how sweepStale tells a dead worker's dir from
// a live one. The file is locked under a staging name and renamed afterwards, so
// no other worker can ever see a lock file in a live dir that is not yet locked.
func acquireLock(directory string) (*os.File, error) {
	staging := filepath.Join(directory, lockStagingName)
	lockHandle, err := os.OpenFile(staging, os.O_CREATE|os.O_RDWR, lockFilePerm)
	if err != nil {
		return nil, fmt.Errorf("create lock file: %w", err)
	}
	if err := syscall.Flock(int(lockHandle.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lockHandle.Close()
		return nil, fmt.Errorf("lock worker dir: %w", err)
	}
	if err := os.Rename(staging, filepath.Join(directory, lockFileName)); err != nil {
		_ = lockHandle.Close()
		return nil, fmt.Errorf("publish lock file: %w", err)
	}
	return lockHandle, nil
}

// sweepStale removes worker dirs in tempRoot left behind by workers that were
// killed. A dir is only removed when its lock can be taken, so live workers,
// dirs still being created (no lock file yet) and ownName are never touched.
// Best effort: every error is ignored.
func sweepStale(ctx context.Context, tempRoot, ownName string) {
	entries, err := os.ReadDir(tempRoot)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		if entry.Name() == ownName || !strings.HasPrefix(entry.Name(), workerDirPattern) {
			continue
		}
		removeIfAbandoned(filepath.Join(tempRoot, entry.Name()))
	}
}

func removeIfAbandoned(directory string) {
	lockHandle, err := os.Open(filepath.Join(directory, lockFileName))
	if err != nil {
		return
	}
	defer func() { _ = lockHandle.Close() }()
	if err := syscall.Flock(int(lockHandle.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return
	}
	_ = os.RemoveAll(directory)
}
