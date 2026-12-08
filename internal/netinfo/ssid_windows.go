//go:build windows

package netinfo

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func platformCurrentSSID(ctx context.Context) (string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	out, err := exec.CommandContext(runCtx, "netsh", "wlan", "show", "interfaces").Output()
	if err != nil {
		return "", ErrNotConnected
	}

	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if !strings.HasPrefix(line, "SSID") || strings.HasPrefix(line, "BSSID") {
			continue
		}
		_, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		ssid := strings.TrimSpace(value)
		if ssid == "" {
			return "", ErrNotConnected
		}
		if strings.Contains(strings.ToLower(ssid), "redacted") {
			return "", ErrLocationPermission
		}
		return ssid, nil
	}
	return "", ErrNotConnected
}
