package daemon

import (
	"context"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
)

// checkTarget resolves the SSID when configured and reports whether the portal
// check should run. It fills status.Details.CurrentSSID/OnTargetNetwork.
func (d *Daemon) checkTarget(ctx context.Context, c *cycle) bool {
	onTarget := true
	if d.cfg.TargetSSID != "" {
		onTarget = d.matchTargetSSID(ctx, c)
	} else if d.ssid != nil {
		started := time.Now()
		if ssid, err := d.ssid.CurrentSSID(ctx); err == nil {
			c.status.Details.CurrentSSID = ssid
		} else {
			c.debug("ssid lookup failed", "ssid",
				"reason", safeReason(err),
				"duration_ms", durationMS(started),
			)
		}
	}
	c.status.Details.OnTargetNetwork = onTarget

	if onTarget {
		return true
	}
	c.status.State = plugin.StateDisconnected
	c.status.Details.InternetOnline = false
	c.warn("skipping portal check: not on target network", "portal_check_skipped",
		"error_code", "not_on_target_network",
		"reason", "not_on_target_network",
		"on_target_network", onTarget,
		"current_ssid", c.status.Details.CurrentSSID,
		"target_ssid", d.cfg.TargetSSID,
	)
	return false
}

func (d *Daemon) matchTargetSSID(ctx context.Context, c *cycle) bool {
	started := time.Now()
	if d.ssid == nil {
		c.warn("ssid lookup failed", "ssid",
			"error_code", "ssid_lookup_failed",
			"reason", "ssid_provider_missing",
			"duration_ms", durationMS(started),
		)
		return false
	}
	ssid, err := d.ssid.CurrentSSID(ctx)
	duration := durationMS(started)
	if err != nil {
		c.warn("ssid lookup failed", "ssid",
			"error_code", "ssid_lookup_failed",
			"reason", safeReason(err),
			"duration_ms", duration,
		)
		return false
	}
	c.status.Details.CurrentSSID = ssid
	onTarget := ssid == d.cfg.TargetSSID
	c.debug("ssid checked", "ssid",
		"current_ssid", ssid,
		"on_target_network", onTarget,
		"duration_ms", duration,
	)
	return onTarget
}
