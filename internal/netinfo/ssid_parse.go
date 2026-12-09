package netinfo

import "strings"

// parseNetshSSID extracts the SSID (not BSSID) from `netsh wlan show
// interfaces` output. Windows OEM code pages are not transcoded; see README
// platform notes.
func parseNetshSSID(out string) (string, error) {
	for _, line := range strings.Split(out, "\n") {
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

// parseNetworksetup extracts the SSID from `networksetup
// -getairportnetwork <iface>` output.
func parseNetworksetup(out string) (string, error) {
	line := strings.TrimSpace(strings.TrimSuffix(out, "\r"))
	if strings.Contains(strings.ToLower(line), "not associated") {
		return "", ErrNotConnected
	}
	if !strings.Contains(line, "Current Wi-Fi Network") {
		return "", ErrNotConnected
	}
	_, value, ok := strings.Cut(line, ":")
	if !ok {
		return "", ErrNotConnected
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
