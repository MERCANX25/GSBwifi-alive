// Package netinfo provides an optional, read-only view of the currently
// connected Wi-Fi SSID. It never changes radio state, connection priority or
// the active network; those responsibilities belong to wifiSentinel.
package netinfo

import (
	"context"
	"errors"
)

var (
	// ErrNotConnected means no active Wi-Fi association was found.
	ErrNotConnected = errors.New("no active wifi connection")
	// ErrLocationPermission means the OS hides the SSID until location
	// permission is granted (Windows 11 24H2+, macOS 14+).
	ErrLocationPermission = errors.New("wifi ssid unavailable: location permission required")
)

// SSIDProvider returns the current SSID. It is an optional filter source:
// gsbwifi-alive works without it.
type SSIDProvider interface {
	CurrentSSID(ctx context.Context) (string, error)
}

// Provider is the OS-native SSID provider.
type Provider struct{}

// CurrentSSID implements SSIDProvider.
func (Provider) CurrentSSID(ctx context.Context) (string, error) {
	return DetectCurrentSSID(ctx)
}

// DetectCurrentSSID returns the SSID of the active Wi-Fi connection on the
// current platform.
func DetectCurrentSSID(ctx context.Context) (string, error) {
	return platformCurrentSSID(ctx)
}
