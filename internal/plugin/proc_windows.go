//go:build windows

package plugin

import "os"

// ProcessAlive reports whether pid refers to a live process. On Windows
// os.FindProcess opens a process handle and fails when the process is gone.
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	_ = process.Release()
	return true
}
