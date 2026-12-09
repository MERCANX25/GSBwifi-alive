package daemon

import (
	"errors"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

func durationMS(started time.Time) int64 {
	if started.IsZero() {
		return 0
	}
	elapsed := time.Since(started).Milliseconds()
	if elapsed < 0 {
		return 0
	}
	return elapsed
}

func safeReason(err error) string {
	if err == nil {
		return ""
	}
	if reason := portal.ReasonOf(err); reason != "" {
		return reason
	}
	return string(portal.CodeOf(err))
}

func safeOSReason(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, os.ErrPermission) {
		return "permission_denied"
	}
	if errors.Is(err, os.ErrNotExist) {
		return "not_found"
	}
	if errors.Is(err, os.ErrExist) {
		return "already_exists"
	}
	if errors.Is(err, os.ErrClosed) {
		return "closed"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "permission denied") || strings.Contains(msg, "access denied") || strings.Contains(msg, "read-only"):
		return "permission_denied"
	case strings.Contains(msg, "no space") || strings.Contains(msg, "disk full"):
		return "disk_full"
	case strings.Contains(msg, "sharing violation") || strings.Contains(msg, "being used by another process") || strings.Contains(msg, "locked"):
		return "file_locked"
	case strings.Contains(msg, "not found") || strings.Contains(msg, "cannot find"):
		return "not_found"
	default:
		return "io_error"
	}
}

func (d *Daemon) portalHost() string {
	if provider, ok := d.portal.(interface{ LoginHost() string }); ok {
		return provider.LoginHost()
	}
	return ""
}

func urlHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}
