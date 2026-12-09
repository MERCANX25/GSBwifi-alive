//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || windows)

package plugin

import "os"

// Platforms without a supported file lock fall back to "never busy".
func tryLockFile(*os.File) error { return nil }
func unlockFile(*os.File) error  { return nil }
