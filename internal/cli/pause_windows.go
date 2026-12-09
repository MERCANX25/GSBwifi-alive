//go:build windows

package cli

import (
	"syscall"
	"unsafe"
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
)

// launchedFromExplorer reports whether this console process is likely the only
// process attached to its console window (typical for double-click launches).
// When true, the console would disappear immediately on exit, so we should pause.
func launchedFromExplorer() bool {
	var pids [2]uint32
	r, _, _ := procGetConsoleProcessList.Call(
		uintptr(unsafe.Pointer(&pids[0])),
		uintptr(len(pids)),
	)
	// r == 1 means only this process is attached to the console.
	return r == 1
}
