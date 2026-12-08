// Package daemon runs the periodic captive-portal keep-alive loop.
//
// gsbwifi-alive deliberately does not touch the Wi-Fi radio, connection
// priority or failover; those responsibilities belong to wifiSentinel. This
// package only observes the SSID (optional filter), probes connectivity and
// logs in when the configured portal asks for it.
package daemon

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/logx"
	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

// Portal is the subset of portal.Portal used by the daemon.
type Portal interface {
	CheckInternet(ctx context.Context) (portal.CheckResult, error)
	Login(ctx context.Context, tcKimlik, sifre string) error
}

// SSIDProvider supplies the current SSID for the optional target filter.
type SSIDProvider interface {
	CurrentSSID(ctx context.Context) (string, error)
}

// Options configures a Daemon.
type Options struct {
	Config  *config.Config
	Portal  Portal
	SSID    SSIDProvider
	Logger  *slog.Logger
	Version string
	Now     func() time.Time
}

// Daemon owns the keep-alive loop and the runtime state file.
type Daemon struct {
	cfg     *config.Config
	portal  Portal
	ssid    SSIDProvider
	log     *slog.Logger
	version string
	now     func() time.Time

	running     bool
	lastLoginAt string
	failures    int

	mu     sync.Mutex
	status plugin.Status
}

// New creates a daemon. The persisted status is loaded so that last_login_at
// survives restarts.
func New(opts Options) (*Daemon, error) {
	if opts.Config == nil {
		return nil, errors.New("daemon: config is required")
	}
	if opts.Portal == nil {
		return nil, errors.New("daemon: portal is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = logx.NewDiscardLogger()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	d := &Daemon{
		cfg:     opts.Config,
		portal:  opts.Portal,
		ssid:    opts.SSID,
		log:     logger,
		version: opts.Version,
		now:     now,
		status:  plugin.NewStatus(opts.Version),
	}
	if d.cfg != nil {
		if previous, err := plugin.ReadStatus(d.cfg.Paths.StateDir); err == nil {
			d.lastLoginAt = previous.Details.LastLoginAt
		}
	}
	return d, nil
}

// Status returns the most recently written status snapshot.
func (d *Daemon) Status() plugin.Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.status
}

// Run executes a cycle immediately and then repeatedly until ctx is
// cancelled. Shutdown is graceful: the final status is marked not running.
func (d *Daemon) Run(ctx context.Context) error {
	d.running = true
	d.log.Info("daemon started",
		"interval_seconds", int(d.cfg.CheckInterval/time.Second),
		"target_ssid_filter", d.cfg.TargetSSID != "",
		"state_dir", d.cfg.Paths.StateDir,
		"log_dir", d.cfg.Paths.LogDir,
	)
	defer func() {
		d.running = false
		status := d.Status()
		status.Running = false
		d.persist(status)
		d.log.Info("daemon stopped")
	}()

	for {
		status := d.Cycle(ctx)
		delay := d.nextDelay(status.State)

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}

// Once performs a single cycle and leaves the status marked not running.
func (d *Daemon) Once(ctx context.Context) plugin.Status {
	status := d.Cycle(ctx)
	status.Running = false
	d.persist(status)
	return status
}

// Cycle performs one probe/login round and persists the resulting status.
func (d *Daemon) Cycle(ctx context.Context) plugin.Status {
	now := d.now()
	status := plugin.NewStatus(d.version)
	status.Running = d.running
	status.LastCheckAt = now.Format(time.RFC3339)
	status.Details.TargetSSID = d.cfg.TargetSSID
	status.Details.LastLoginAt = d.lastLoginAt

	onTarget := true
	if d.cfg.TargetSSID != "" {
		if d.ssid == nil {
			onTarget = false
		} else {
			ssid, err := d.ssid.CurrentSSID(ctx)
			if err != nil {
				d.log.Debug("ssid lookup failed", "error", err)
				onTarget = false
			} else {
				status.Details.CurrentSSID = ssid
				onTarget = ssid == d.cfg.TargetSSID
			}
		}
	} else if d.ssid != nil {
		if ssid, err := d.ssid.CurrentSSID(ctx); err == nil {
			status.Details.CurrentSSID = ssid
		}
	}
	status.Details.OnTargetNetwork = onTarget

	if !onTarget {
		status.State = plugin.StateDisconnected
		status.Details.InternetOnline = false
		d.log.Debug("skipping portal check: not on target network", "target_ssid_filter", d.cfg.TargetSSID != "")
		d.finish(&status)
		return status
	}

	result, err := d.portal.CheckInternet(ctx)
	if err != nil {
		status.State = plugin.StateDisconnected
		status.LastError = string(portal.CodeOf(err))
		d.log.Warn("connectivity check failed", "error_code", status.LastError)
		d.finish(&status)
		return status
	}

	switch result.Status {
	case portal.StatusConnected:
		status.State = plugin.StateConnected
		status.Details.InternetOnline = true
	case portal.StatusPortalLoginNeeded:
		status.State = plugin.StateLoginInProgress
		status.Details.InternetOnline = false
		d.log.Info("captive portal detected; attempting login")
		d.persist(status)

		if loginErr := d.portal.Login(ctx, d.cfg.Credentials.TCKimlik, d.cfg.Credentials.Sifre); loginErr != nil {
			status.LastError = string(portal.CodeOf(loginErr))
			if status.LastError == string(portal.CodeCaptchaRequired) {
				status.State = plugin.StateCaptchaRequired
				d.log.Warn("portal requires human verification; backing off", "error_code", status.LastError)
			} else {
				status.State = plugin.StateLoginFailed
				d.log.Warn("portal login failed", "error_code", status.LastError)
			}
			d.finish(&status)
			return status
		}

		verify, verifyErr := d.portal.CheckInternet(ctx)
		if verifyErr == nil && verify.Status == portal.StatusConnected {
			status.State = plugin.StateConnected
			status.Details.InternetOnline = true
			status.Details.LastLoginAt = now.Format(time.RFC3339)
			d.lastLoginAt = status.Details.LastLoginAt
			d.log.Info("portal login succeeded")
		} else {
			status.State = plugin.StateLoginFailed
			if verifyErr != nil {
				status.LastError = string(portal.CodeOf(verifyErr))
			}
			d.log.Warn("portal login could not be verified", "error_code", status.LastError)
		}
	default:
		status.State = plugin.StateDisconnected
		status.Details.InternetOnline = false
	}

	d.finish(&status)
	return status
}

func (d *Daemon) finish(status *plugin.Status) {
	if status.State == plugin.StateConnected {
		status.LastError = ""
	}
	d.logCycle(*status)
	d.persist(*status)
}

func (d *Daemon) logCycle(status plugin.Status) {
	attrs := []any{
		"state", status.State,
		"running", status.Running,
		"internet_online", status.Details.InternetOnline,
		"on_target_network", status.Details.OnTargetNetwork,
	}
	if status.Details.CurrentSSID != "" {
		attrs = append(attrs, "current_ssid", status.Details.CurrentSSID)
	}
	if status.LastError != "" {
		attrs = append(attrs, "error_code", status.LastError)
	}
	switch status.State {
	case plugin.StateConnected:
		d.log.Info("connectivity cycle", attrs...)
	case plugin.StateCaptchaRequired, plugin.StateLoginFailed, plugin.StateDisconnected:
		d.log.Warn("connectivity cycle", attrs...)
	default:
		d.log.Info("connectivity cycle", attrs...)
	}
}

func (d *Daemon) persist(status plugin.Status) {
	status.SchemaVersion = plugin.SchemaVersion
	d.mu.Lock()
	d.status = status
	d.mu.Unlock()
	if d.cfg == nil || d.cfg.Paths.StateDir == "" {
		return
	}
	if err := plugin.WriteStatus(d.cfg.Paths.StateDir, status); err != nil {
		d.log.Error("write status file failed", "error", err)
	}
}

// nextDelay implements backoff for repeated failures. A successful cycle
// always returns to the configured interval.
func (d *Daemon) nextDelay(state string) time.Duration {
	base := d.cfg.CheckInterval
	switch state {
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
