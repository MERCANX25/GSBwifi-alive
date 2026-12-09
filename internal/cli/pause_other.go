//go:build !windows

package cli

func launchedFromExplorer() bool { return false }
