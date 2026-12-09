//go:build windows

package plugin

import (
	"os"
	"testing"
)

func TestProcessAliveCurrentProcess(t *testing.T) {
	if !ProcessAlive(os.Getpid()) {
		t.Fatal("the current process must be alive")
	}
}

func TestProcessAliveInvalidPID(t *testing.T) {
	for _, pid := range []int{0, -1, 1 << 30} {
		if ProcessAlive(pid) {
			t.Fatalf("pid %d must not be reported alive", pid)
		}
	}
}
