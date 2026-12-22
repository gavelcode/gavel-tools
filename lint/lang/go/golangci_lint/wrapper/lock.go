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
