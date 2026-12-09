package daemon

import (
	"context"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

// Cycle performs one probe/login round and persists the resulting status.
func (d *Daemon) Cycle(ctx context.Context) plugin.Status {
	c := d.newCycle()

	if d.loginSuspended() {
		d.refreshCredentialState()
	} else {
		d.credentialKey = d.currentCredentialKey()
	}

	c.info("cycle started", "cycle_started",
		"target_ssid_filter", d.cfg.TargetSSID != "",
		"check_interval_seconds", int(d.cfg.CheckInterval/time.Second),
	)

	if !d.checkTarget(ctx, c) {
		return c.finish(d)
	}

	result, err := d.probe(ctx, c)
	if err != nil {
		return c.finish(d)
	}

	switch result.Status {
	case portal.StatusConnected:
		c.status.State = plugin.StateConnected
		c.status.Details.InternetOnline = true
	case portal.StatusPortalLoginNeeded:
		c.status.State = plugin.StateLoginInProgress
		c.status.Details.InternetOnline = false
		if d.loginSuspended() {
			d.suspendLogin(c)
			return c.finish(d)
		}
		if err := d.login(ctx, c, result); err != nil {
			return c.finish(d)
		}
		d.verify(ctx, c)
	default:
		c.status.State = plugin.StateDisconnected
		c.status.Details.InternetOnline = false
		c.warn("unexpected connectivity check result", "portal_check",
			"check_status", string(result.Status),
			"error_code", string(portal.CodeHTTPError),
			"reason", "unexpected_check_status",
		)
	}

	return c.finish(d)
}
