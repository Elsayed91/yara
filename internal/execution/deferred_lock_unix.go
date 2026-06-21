//go:build unix

package execution

import (
	"os"
	"path/filepath"
	"syscall"

	"github.com/Elsayed91/yara/internal/config"
)

// acquireDeferredLock takes an exclusive advisory lock (flock) on a lockfile in
// the project's .yara directory, serializing the deferred.json
// read-modify-write cycle across processes. It blocks until the lock is
// available; contention windows are microseconds (a load + atomic write), never
// the duration of an agent run. The returned function releases the lock and
// closes the file.
//
// The lock lives on a separate ".lock" file rather than deferred.json itself so
// the atomic rename in writeDeferredState (which replaces the inode) cannot
// invalidate it. flock is released automatically when the process dies, which
// avoids the stale-lock problem an O_EXCL lockfile would have on a crash.
func acquireDeferredLock(workDir string) (func(), error) {
	yarDir, err := config.GetYarDir(workDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(yarDir, 0o755); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(yarDir, "deferred.json.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
