package daemon

import (
	"os"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

// captchaStopAfter is the number of consecutive CAPTCHA challenges after which
// automatic login attempts stop until the process restarts.
const captchaStopAfter = 3

// currentCredentialKey identifies the credentials in use, including the .env
// modification time so that edits are detected even when values repeat.
func (d *Daemon) currentCredentialKey() string {
	var envMod string
	if d.cfg != nil && d.cfg.Paths.EnvFile != "" {
		if info, err := os.Stat(d.cfg.Paths.EnvFile); err == nil {
			envMod = info.ModTime().UTC().Format(time.RFC3339Nano)
		}
	}
	return d.cfg.Credentials.TCKimlik + "\x00" + d.cfg.Credentials.Sifre + "\x00" + envMod
}

// refreshCredentialState re-reads the configuration while automatic login is
// suspended and resumes once the credentials change.
func (d *Daemon) refreshCredentialState() {
	if d.cfg == nil {
		return
	}
	if d.reload != nil {
		if cfg, err := d.reload(); err == nil && cfg != nil {
			d.cfg.Credentials = cfg.Credentials
		}
	}
	key := d.currentCredentialKey()
	if key == d.credentialKey {
		return
	}
	d.credentialKey = key
	d.rejected = false
	d.rejectedLogged = false
	d.captchaStreak = 0
	d.log.Info("credentials changed; automatic login re-enabled",
		"phase", "login",
		"reason", "credentials_changed",
	)
}

func (d *Daemon) loginSuspended() bool {
	return d.rejected || d.captchaStreak >= captchaStopAfter
}

// suspendLogin marks the round without attempting a login.
func (d *Daemon) suspendLogin(c *cycle) {
	if d.rejected {
		c.status.State = plugin.StateLoginFailed
		c.status.LastError = string(portal.CodeInvalidCredentials)
		c.debug("portal login skipped: credentials were rejected", "login",
			"error_code", c.status.LastError,
			"reason", "credentials_rejected",
			"hint", "gsbwifi-alive settings set",
		)
		return
	}
	c.status.State = plugin.StateCaptchaRequired
	c.status.LastError = string(portal.CodeCaptchaRequired)
	c.debug("portal login skipped: captcha repeated", "login",
		"error_code", c.status.LastError,
		"reason", "captcha_repeated",
	)
}
