//go:build !unix && !windows

package plugin

// ProcessAlive is not implemented on this platform.
func ProcessAlive(int) bool { return false }
