//go:build !windows

package main

import "os"

func launchedFromExplorer() bool { return false }

func stdinIsTerminal() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}
