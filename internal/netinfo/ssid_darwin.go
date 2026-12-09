//go:build darwin

package netinfo

import (
	"context"
	"errors"
	"os/exec"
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
		ssid, parseErr := parseNetworksetup(string(out))
		if parseErr == nil {
			return ssid, nil
		}
		if errors.Is(parseErr, ErrLocationPermission) {
			return "", parseErr
		}
	}
	return "", ErrNotConnected
}
