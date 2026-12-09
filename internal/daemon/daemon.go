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
