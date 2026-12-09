//go:build windows

package netinfo

import (
	"context"
	"os/exec"
	"time"
)

func platformCurrentSSID(ctx context.Context) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	out, err := exec.CommandContext(runCtx, "netsh", "wlan", "show", "interfaces").Output()
	if err != nil {
		return "", ErrNotConnected
	}
	return parseNetshSSID(string(out))
}
