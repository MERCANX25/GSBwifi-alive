//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package plugin

import (
	"errors"
	"os"
	"syscall"
)

// tryLockFile takes an exclusive, non-blocking OS lock on f.
// It returns errLockBusy when another descriptor holds the lock.
func tryLockFile(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return errLockBusy
	}
	return err
}

func unlockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
