package daemon

import (
	"context"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

// probe runs the connectivity check and records the classified failure.
func (d *Daemon) probe(ctx context.Context, c *cycle) (portal.CheckResult, error) {
	started := time.Now()
	result, err := d.portal.CheckInternet(ctx)
	duration := durationMS(started)
	checkStatus := string(portal.StatusDisconnected)
	if err == nil {
		checkStatus = string(result.Status)
	}
	attrs := []any{
		"check_status", checkStatus,
		"duration_ms", duration,
		"portal_host", d.portalHost(),
		"location_present", result.Location != "",
	}
	if result.Location != "" {
		attrs = append(attrs, "location_host", urlHost(result.Location))
	}
	if err != nil {
		c.status.State = plugin.StateDisconnected
		c.status.LastError = string(portal.CodeOf(err))
		attrs = append(attrs,
			"error_code", c.status.LastError,
			"reason", safeReason(err),
			"http_status", portal.HTTPStatusOf(err),
		)
		c.warn("connectivity check failed", "portal_check", attrs...)
		return result, err
	}
	c.info("connectivity check completed", "portal_check", attrs...)
	return result, nil
}

// login attempts the portal login and records the outcome. It returns the
// login error so Cycle can finish the round early.
func (d *Daemon) login(ctx context.Context, c *cycle, result portal.CheckResult) error {
	c.info("captive portal detected; attempting login", "portal_check",
		"check_status", string(result.Status),
		"portal_host", d.portalHost(),
		"location_host", urlHost(result.Location),
	)
	d.persist(c.status)
	if d.onLoginStart != nil {
		d.onLoginStart()
	}

	started := time.Now()
	c.info("portal login started", "login", "portal_host", d.portalHost())
	loginErr := d.portal.Login(ctx, d.cfg.Credentials.TCKimlik, d.cfg.Credentials.Sifre)
	c.loginMS = durationMS(started)
	if loginErr == nil {
		c.info("portal login request accepted", "login",
			"duration_ms", c.loginMS,
			"portal_host", d.portalHost(),
		)
		return nil
	}

	c.status.LastError = string(portal.CodeOf(loginErr))
	attrs := []any{
		"error_code", c.status.LastError,
		"reason", safeReason(loginErr),
		"http_status", portal.HTTPStatusOf(loginErr),
		"duration_ms", c.loginMS,
		"portal_host", d.portalHost(),
	}
	if c.status.LastError == string(portal.CodeCaptchaRequired) {
		c.status.State = plugin.StateCaptchaRequired
		d.captchaStreak++
		c.warn("portal requires human verification; backing off", "login", attrs...)
	} else {
		c.status.State = plugin.StateLoginFailed
		d.captchaStreak = 0
		if c.status.LastError == string(portal.CodeInvalidCredentials) {
			d.rejected = true
			if !d.rejectedLogged {
				d.rejectedLogged = true
				c.warn("kimlik reddedildi; otomatik giriş durduruldu. Düzeltmek için: gsbwifi-alive settings set", "login", attrs...)
			}
		}
	}
	c.warn("portal login failed", "login", attrs...)
	return loginErr
}

// verify re-checks connectivity after login and records success or failure.
func (d *Daemon) verify(ctx context.Context, c *cycle) {
	started := time.Now()
	verify, verifyErr := d.portal.CheckInternet(ctx)
	verifyStatus := string(portal.StatusDisconnected)
	if verifyErr == nil {
		verifyStatus = string(verify.Status)
	}
	attrs := []any{
		"verify_status", verifyStatus,
		"duration_ms", durationMS(started),
		"login_duration_ms", c.loginMS,
		"portal_host", d.portalHost(),
	}
	if verify.Location != "" {
		attrs = append(attrs, "location_host", urlHost(verify.Location))
	}
	if verifyErr == nil && verify.Status == portal.StatusConnected {
		c.status.State = plugin.StateConnected
		c.status.Details.InternetOnline = true
		c.status.Details.LastLoginAt = c.now.Format(time.RFC3339)
		d.lastLoginAt = c.status.Details.LastLoginAt
		d.rejected = false
		d.rejectedLogged = false
		d.captchaStreak = 0
		c.info("portal login succeeded", "verify", attrs...)
		return
	}

	c.status.State = plugin.StateLoginFailed
	if verifyErr != nil {
		c.status.LastError = string(portal.CodeOf(verifyErr))
		attrs = append(attrs,
			"error_code", c.status.LastError,
			"reason", safeReason(verifyErr),
			"http_status", portal.HTTPStatusOf(verifyErr),
		)
	} else {
		c.status.LastError = string(portal.CodeHTTPError)
		attrs = append(attrs,
			"error_code", c.status.LastError,
			"reason", "login_not_effective",
			"expected_status", string(portal.StatusConnected),
		)
	}
	c.warn("portal login could not be verified", "verify", attrs...)
}
