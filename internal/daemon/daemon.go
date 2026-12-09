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
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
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
	// Reload re-reads the configuration. It lets the daemon notice credentials
	// that were fixed with `settings set` without a restart. Optional.
	Reload func() (*config.Config, error)
	// SkipStateWrite keeps once/check runs from overwriting the state file of a
	// live daemon.
	SkipStateWrite bool
	// OnCycle receives the final status of every cycle. The daemon never prints
	// to the terminal itself.
	OnCycle func(plugin.Status)
	// OnLoginStart fires when a captive portal is found and a login is about to
	// be attempted.
	OnLoginStart func()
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
	cycleSeq    int

	reload         func() (*config.Config, error)
	credentialKey  string
	rejected       bool
	rejectedLogged bool
	captchaStreak  int
	skipStateWrite bool
	onCycle        func(plugin.Status)
	onLoginStart   func()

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
		cfg:            opts.Config,
		portal:         opts.Portal,
		ssid:           opts.SSID,
		log:            logger,
		version:        opts.Version,
		now:            now,
		reload:         opts.Reload,
		status:         plugin.NewStatus(opts.Version),
		skipStateWrite: opts.SkipStateWrite,
		onCycle:        opts.OnCycle,
		onLoginStart:   opts.OnLoginStart,
	}
	d.credentialKey = d.currentCredentialKey()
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

// captchaStopAfter is the number of consecutive CAPTCHA challenges after which
// automatic login attempts stop until the process restarts.
const captchaStopAfter = 3

// fastPollInterval is used while disconnected so the portal is noticed quickly.
const fastPollInterval = 10 * time.Second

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

// Run executes a cycle immediately and then repeatedly until ctx is
// cancelled. Shutdown is graceful: the final status is marked not running.
func (d *Daemon) Run(ctx context.Context) error {
	runStarted := time.Now()
	d.running = true
	d.log.Info("daemon started",
		"interval_seconds", int(d.cfg.CheckInterval/time.Second),
		"check_interval_ms", d.cfg.CheckInterval.Milliseconds(),
		"target_ssid_filter", d.cfg.TargetSSID != "",
		"target_ssid", d.cfg.TargetSSID,
		"state_dir", d.cfg.Paths.StateDir,
		"log_dir", d.cfg.Paths.LogDir,
		"check_stage", "startup",
	)
	defer func() {
		d.running = false
		status := d.Status()
		status.Running = false
		d.persist(status)
		stopReason := "shutdown"
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				stopReason = "context_cancelled"
			} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				stopReason = "context_deadline_exceeded"
			} else {
				stopReason = "context_stopped"
			}
		}
		d.log.Info("daemon stopped",
			"reason", stopReason,
			"cycle_count", d.cycleSeq,
			"failures", d.failures,
			"duration_ms", durationMS(runStarted),
			"last_error", status.LastError,
			"state", status.State,
		)
	}()

	for {
		status := d.Cycle(ctx)
		if d.onCycle != nil {
			d.onCycle(status)
		}
		delay := d.nextDelay(status.State)
		multiplier := 1 << uint(min(d.failures, 4))
		if status.State != plugin.StateLoginFailed && status.State != plugin.StateCaptchaRequired {
			multiplier = 1
		}
		cycleID := fmt.Sprintf("cycle-%d", d.cycleSeq)
		nextCheckAt := time.Now().Add(delay)
		d.log.Info("next cycle scheduled",
			"cycle_id", cycleID,
			"phase", "next_cycle",
			"state", status.State,
			"error_code", status.LastError,
			"delay_ms", delay.Milliseconds(),
			"check_interval_ms", d.cfg.CheckInterval.Milliseconds(),
			"backoff_multiplier", multiplier,
			"failures", d.failures,
			"next_check_at", nextCheckAt.Format(time.RFC3339),
		)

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
	cycleStarted := time.Now()
	now := d.now()
	d.cycleSeq++
	cycleID := fmt.Sprintf("cycle-%d", d.cycleSeq)
	cycleSeq := d.cycleSeq

	if d.loginSuspended() {
		d.refreshCredentialState()
	} else {
		d.credentialKey = d.currentCredentialKey()
	}

	status := plugin.NewStatus(d.version)
	status.Running = d.running
	status.LastCheckAt = now.Format(time.RFC3339)
	status.Details.TargetSSID = d.cfg.TargetSSID
	status.Details.LastLoginAt = d.lastLoginAt

	d.log.Info("cycle started",
		"cycle_id", cycleID,
		"cycle_seq", cycleSeq,
		"phase", "cycle_started",
		"target_ssid_filter", d.cfg.TargetSSID != "",
		"check_interval_seconds", int(d.cfg.CheckInterval/time.Second),
	)

	onTarget := true
	if d.cfg.TargetSSID != "" {
		ssidStarted := time.Now()
		if d.ssid == nil {
			onTarget = false
			d.log.Warn("ssid lookup failed",
				"cycle_id", cycleID,
				"phase", "ssid",
				"error_code", "ssid_lookup_failed",
				"reason", "ssid_provider_missing",
				"duration_ms", durationMS(ssidStarted),
			)
		} else {
			ssid, err := d.ssid.CurrentSSID(ctx)
			ssidDuration := durationMS(ssidStarted)
			if err != nil {
				d.log.Warn("ssid lookup failed",
					"cycle_id", cycleID,
					"phase", "ssid",
					"error_code", "ssid_lookup_failed",
					"reason", safeReason(err),
					"ssid_error", "ssid_lookup_failed",
					"ssid_reason", safeReason(err),
					"duration_ms", ssidDuration,
				)
				onTarget = false
			} else {
				status.Details.CurrentSSID = ssid
				onTarget = ssid == d.cfg.TargetSSID
				d.log.Debug("ssid checked",
					"cycle_id", cycleID,
					"phase", "ssid",
					"current_ssid", ssid,
					"on_target_network", onTarget,
					"duration_ms", ssidDuration,
				)
			}
		}
	} else if d.ssid != nil {
		ssidStarted := time.Now()
		if ssid, err := d.ssid.CurrentSSID(ctx); err == nil {
			status.Details.CurrentSSID = ssid
		} else {
			d.log.Debug("ssid lookup failed",
				"cycle_id", cycleID,
				"phase", "ssid",
				"reason", safeReason(err),
				"duration_ms", durationMS(ssidStarted),
			)
		}
	}
	status.Details.OnTargetNetwork = onTarget

	if !onTarget {
		status.State = plugin.StateDisconnected
		status.Details.InternetOnline = false
		d.log.Warn("skipping portal check: not on target network",
			"cycle_id", cycleID,
			"phase", "portal_check_skipped",
			"error_code", "not_on_target_network",
			"reason", "not_on_target_network",
			"on_target_network", onTarget,
			"current_ssid", status.Details.CurrentSSID,
			"target_ssid", d.cfg.TargetSSID,
		)
		d.finishCycle(&status, cycleID, cycleSeq, cycleStarted)
		return status
	}

	checkStarted := time.Now()
	result, err := d.portal.CheckInternet(ctx)
	checkDuration := durationMS(checkStarted)
	checkStatus := string(portal.StatusDisconnected)
	if err == nil {
		checkStatus = string(result.Status)
	}
	checkAttrs := []any{
		"cycle_id", cycleID,
		"phase", "portal_check",
		"check_stage", "initial",
		"check_status", checkStatus,
		"check_duration_ms", checkDuration,
		"duration_ms", checkDuration,
		"portal_host", d.portalHost(),
		"location_present", result.Location != "",
	}
	if result.Location != "" {
		checkAttrs = append(checkAttrs, "location_host", urlHost(result.Location))
	}
	if err != nil {
		status.State = plugin.StateDisconnected
		status.LastError = string(portal.CodeOf(err))
		checkAttrs = append(checkAttrs,
			"error_code", status.LastError,
			"reason", safeReason(err),
			"check_error_code", status.LastError,
			"check_reason", safeReason(err),
			"http_status", portal.HTTPStatusOf(err),
		)
		d.log.Warn("connectivity check failed", checkAttrs...)
		d.finishCycle(&status, cycleID, cycleSeq, cycleStarted)
		return status
	}
	d.log.Info("connectivity check completed", checkAttrs...)

	switch result.Status {
	case portal.StatusConnected:
		status.State = plugin.StateConnected
		status.Details.InternetOnline = true
	case portal.StatusPortalLoginNeeded:
		status.State = plugin.StateLoginInProgress
		status.Details.InternetOnline = false
		if d.loginSuspended() {
			d.suspendLogin(&status, cycleID, cycleSeq, cycleStarted)
			return status
		}
		d.log.Info("captive portal detected; attempting login",
			"cycle_id", cycleID,
			"phase", "portal_check",
			"check_status", checkStatus,
			"portal_host", d.portalHost(),
			"location_host", urlHost(result.Location),
		)
		d.persist(status)
		if d.onLoginStart != nil {
			d.onLoginStart()
		}

		loginStarted := time.Now()
		d.log.Info("portal login started",
			"cycle_id", cycleID,
			"phase", "login",
			"portal_host", d.portalHost(),
		)
		loginErr := d.portal.Login(ctx, d.cfg.Credentials.TCKimlik, d.cfg.Credentials.Sifre)
		loginDuration := durationMS(loginStarted)
		if loginErr != nil {
			status.LastError = string(portal.CodeOf(loginErr))
			attrs := []any{
				"cycle_id", cycleID,
				"phase", "login",
				"error_code", status.LastError,
				"reason", safeReason(loginErr),
				"http_status", portal.HTTPStatusOf(loginErr),
				"login_duration_ms", loginDuration,
				"duration_ms", loginDuration,
				"portal_host", d.portalHost(),
			}
			if status.LastError == string(portal.CodeCaptchaRequired) {
				status.State = plugin.StateCaptchaRequired
				d.captchaStreak++
				d.log.Warn("portal requires human verification; backing off", attrs...)
				// Keep explicit message for operators scanning logs.
				d.log.Warn("portal login failed", attrs...)
			} else {
				status.State = plugin.StateLoginFailed
				if status.LastError == string(portal.CodeInvalidCredentials) {
					d.rejected = true
					if !d.rejectedLogged {
						d.rejectedLogged = true
						d.log.Warn("kimlik reddedildi; otomatik giriş durduruldu. Düzeltmek için: gsbwifi-alive settings set", attrs...)
					}
				}
				d.log.Warn("portal login failed", attrs...)
			}
			d.finishCycle(&status, cycleID, cycleSeq, cycleStarted)
			return status
		}
		d.log.Info("portal login request accepted",
			"cycle_id", cycleID,
			"phase", "login",
			"login_duration_ms", loginDuration,
			"duration_ms", loginDuration,
			"portal_host", d.portalHost(),
		)

		verifyStarted := time.Now()
		verify, verifyErr := d.portal.CheckInternet(ctx)
		verifyDuration := durationMS(verifyStarted)
		verifyStatus := string(portal.StatusDisconnected)
		if verifyErr == nil {
			verifyStatus = string(verify.Status)
		}
		verifyAttrs := []any{
			"cycle_id", cycleID,
			"phase", "verify",
			"verify_status", verifyStatus,
			"verify_duration_ms", verifyDuration,
			"duration_ms", verifyDuration,
			"login_duration_ms", loginDuration,
			"portal_host", d.portalHost(),
		}
		if verify.Location != "" {
			verifyAttrs = append(verifyAttrs, "location_host", urlHost(verify.Location))
		}
		if verifyErr == nil && verify.Status == portal.StatusConnected {
			status.State = plugin.StateConnected
			status.Details.InternetOnline = true
			status.Details.LastLoginAt = now.Format(time.RFC3339)
			d.lastLoginAt = status.Details.LastLoginAt
			d.rejected = false
			d.rejectedLogged = false
			d.captchaStreak = 0
			d.log.Info("portal login succeeded", verifyAttrs...)
		} else {
			status.State = plugin.StateLoginFailed
			if verifyErr != nil {
				status.LastError = string(portal.CodeOf(verifyErr))
				verifyAttrs = append(verifyAttrs,
					"error_code", status.LastError,
					"reason", safeReason(verifyErr),
					"verify_error_code", status.LastError,
					"verify_reason", safeReason(verifyErr),
					"http_status", portal.HTTPStatusOf(verifyErr),
				)
			} else {
				status.LastError = string(portal.CodeHTTPError)
				verifyAttrs = append(verifyAttrs,
					"error_code", status.LastError,
					"reason", "login_not_effective",
					"verify_error_code", status.LastError,
					"verify_reason", "login_not_effective",
					"expected_status", string(portal.StatusConnected),
				)
			}
			d.log.Warn("portal login could not be verified", verifyAttrs...)
		}
	default:
		status.State = plugin.StateDisconnected
		status.Details.InternetOnline = false
		d.log.Warn("unexpected connectivity check result",
			"cycle_id", cycleID,
			"phase", "portal_check",
			"check_status", checkStatus,
			"error_code", string(portal.CodeHTTPError),
			"reason", "unexpected_check_status",
		)
	}

	d.finishCycle(&status, cycleID, cycleSeq, cycleStarted)
	return status
}

func (d *Daemon) suspendLogin(status *plugin.Status, cycleID string, cycleSeq int, started time.Time) {
	if d.rejected {
		status.State = plugin.StateLoginFailed
		status.LastError = string(portal.CodeInvalidCredentials)
		d.log.Debug("portal login skipped: credentials were rejected",
			"cycle_id", cycleID,
			"phase", "login",
			"error_code", status.LastError,
			"reason", "credentials_rejected",
			"hint", "gsbwifi-alive settings set",
		)
	} else {
		status.State = plugin.StateCaptchaRequired
		status.LastError = string(portal.CodeCaptchaRequired)
		d.log.Debug("portal login skipped: captcha repeated",
			"cycle_id", cycleID,
			"phase", "login",
			"error_code", status.LastError,
			"reason", "captcha_repeated",
		)
	}
	d.finishCycle(status, cycleID, cycleSeq, started)
}

func (d *Daemon) finishCycle(status *plugin.Status, cycleID string, cycleSeq int, started time.Time) {
	if status.State == plugin.StateConnected {
		status.LastError = ""
	}
	d.logCycle(*status, cycleID, cycleSeq, started)
	d.persist(*status)
}

func (d *Daemon) logCycle(status plugin.Status, cycleID string, cycleSeq int, started time.Time) {
	attrs := []any{
		"cycle_id", cycleID,
		"cycle_seq", cycleSeq,
		"phase", "cycle_finished",
		"state", status.State,
		"running", status.Running,
		"internet_online", status.Details.InternetOnline,
		"on_target_network", status.Details.OnTargetNetwork,
		"cycle_duration_ms", durationMS(started),
		"duration_ms", durationMS(started),
	}
	if status.Details.CurrentSSID != "" {
		attrs = append(attrs, "current_ssid", status.Details.CurrentSSID)
	}
	if status.Details.TargetSSID != "" {
		attrs = append(attrs, "target_ssid", status.Details.TargetSSID)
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
	if d.skipStateWrite {
		return
	}
	if d.cfg == nil || d.cfg.Paths.StateDir == "" {
		return
	}
	if err := plugin.WriteStatus(d.cfg.Paths.StateDir, status); err != nil {
		d.log.Error("write status file failed",
			"phase", "status_write",
			"error_code", "status_write",
			"reason", safeOSReason(err),
			"state_path", plugin.StatusPath(d.cfg.Paths.StateDir),
		)
	}
}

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
