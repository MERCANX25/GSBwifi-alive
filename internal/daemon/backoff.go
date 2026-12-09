package daemon

import (
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
)

// fastPollInterval is used while disconnected so the portal is noticed quickly.
const fastPollInterval = 10 * time.Second

// nextDelay implements backoff for repeated failures. A successful cycle
// always returns to the configured interval. When automatic login is
// suspended (rejected credentials or repeated CAPTCHA) the delay stays short
// enough to keep observing connectivity but no login is attempted.
func (d *Daemon) nextDelay(state string) time.Duration {
	base := d.cfg.CheckInterval
	if d.rejected {
		d.failures = 0
		return base
	}
	if d.captchaStreak >= captchaStopAfter {
		d.failures = 0
		return 15 * time.Minute
	}
	switch state {
	case plugin.StateDisconnected:
		// Poll quickly while offline so a fresh portal association is noticed
		// before wifiSentinel's portal grace window expires.
		d.failures = 0
		if base > fastPollInterval {
			return fastPollInterval
		}
		return base
	case plugin.StateCaptchaRequired, plugin.StateLoginFailed:
		d.failures++
		multiplier := 1 << uint(min(d.failures, 4))
		delay := time.Duration(multiplier) * base
		if state == plugin.StateCaptchaRequired {
			if delay > 15*time.Minute {
				delay = 15 * time.Minute
			}
		} else if delay > 5*time.Minute {
			delay = 5 * time.Minute
		}
		return delay
	default:
		d.failures = 0
		return base
	}
}
