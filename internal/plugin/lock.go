package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// LockFileName is the single-run lock file inside StateDir.
const LockFileName = "run.lock"

// AlreadyRunningError reports that another live process owns the run lock.
type AlreadyRunningError struct {
	PID int
}

func (e *AlreadyRunningError) Error() string {
	return fmt.Sprintf("gsbwifi-alive zaten çalışıyor (pid %d)", e.PID)
}

// LockPath returns the lock file path for stateDir.
func LockPath(stateDir string) string {
	return filepath.Join(stateDir, LockFileName)
}

// Lock represents an acquired single-run lock.
type Lock struct {
	path string
	pid  int
}

// AcquireLock creates state_dir/run.lock and writes the current PID. When a
// live process already owns the lock, it returns *AlreadyRunningError. A lock
// left behind by a dead process is taken over.
func AcquireLock(stateDir string) (*Lock, error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, fmt.Errorf("create state directory: %w", err)
	}
	path := LockPath(stateDir)
	for attempt := 0; attempt < 2; attempt++ {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			pid := os.Getpid()
			_, writeErr := fmt.Fprintf(file, "%d\n", pid)
			closeErr := file.Close()
			if writeErr != nil {
				_ = os.Remove(path)
				return nil, fmt.Errorf("write run lock: %w", writeErr)
			}
			if closeErr != nil {
				_ = os.Remove(path)
				return nil, fmt.Errorf("close run lock: %w", closeErr)
			}
			return &Lock{path: path, pid: pid}, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("create run lock: %w", err)
		}
		if pid, held := LockHeld(stateDir); held {
			return nil, &AlreadyRunningError{PID: pid}
		}
		if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			return nil, fmt.Errorf("remove stale run lock: %w", removeErr)
		}
	}
	return nil, errors.New("run lock could not be acquired")
}

// LockHeld reports whether a live process owns the run lock.
func LockHeld(stateDir string) (int, bool) {
	data, err := os.ReadFile(LockPath(stateDir))
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	if !ProcessAlive(pid) {
		return pid, false
	}
	return pid, true
}

// PID returns the PID written by this lock holder.
func (l *Lock) PID() int { return l.pid }

// Release removes the lock file when this process still owns it.
func (l *Lock) Release() error {
	if l == nil || l.path == "" {
		return nil
	}
	if pid, held := LockHeld(filepath.Dir(l.path)); held && pid != l.pid {
		return nil
	}
	if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
