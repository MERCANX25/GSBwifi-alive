//go:build linux

package netinfo

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func platformCurrentSSID(ctx context.Context) (string, error) {
	if out, err := run(ctx, "nmcli", "-t", "-f", "active,ssid", "dev", "wifi"); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
			if !strings.HasPrefix(line, "yes:") {
				continue
			}
			ssid := strings.TrimSpace(strings.TrimPrefix(line, "yes:"))
			// nmcli escapes ':' inside SSIDs as "\:".
			ssid = strings.ReplaceAll(ssid, `\:`, ":")
			if ssid != "" && ssid != "--" {
				return ssid, nil
			}
		}
	}

	if out, err := run(ctx, "iwgetid", "-r"); err == nil {
		ssid := strings.TrimSpace(string(out))
		if ssid != "" {
			return ssid, nil
		}
	}

	return "", ErrNotConnected
}

func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return exec.CommandContext(runCtx, name, args...).Output()
}
