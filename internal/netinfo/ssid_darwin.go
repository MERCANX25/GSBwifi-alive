//go:build darwin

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

	for _, iface := range []string{"en0", "en1", "en2"} {
		out, err := exec.CommandContext(runCtx, "/usr/sbin/networksetup", "-getairportnetwork", iface).Output()
		if err != nil {
			continue
		}
		line := strings.TrimSpace(string(out))
		if strings.Contains(strings.ToLower(line), "not associated") {
			continue
		}
		_, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		ssid := strings.TrimSpace(value)
		if ssid == "" {
			continue
		}
		if strings.Contains(strings.ToLower(ssid), "redacted") {
			return "", ErrLocationPermission
		}
		return ssid, nil
	}
	return "", ErrNotConnected
}
