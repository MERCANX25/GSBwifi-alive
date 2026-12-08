//go:build !linux && !windows && !darwin

package netinfo

import "context"

func platformCurrentSSID(context.Context) (string, error) {
	return "", ErrNotConnected
}
