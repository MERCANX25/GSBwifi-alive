package daemon

import (
	"log/slog"
	"strconv"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
)

// cycle carries the per-round context so every log line shares cycle_id,
// cycle_seq, and phase without repeating them at each call site.
type cycle struct {
	id      string
	seq     int
	started time.Time
	now     time.Time
	status  plugin.Status
	log     *slog.Logger
	loginMS int64
}

func (d *Daemon) newCycle() *cycle {
	d.cycleSeq++
	now := d.now()
	c := &cycle{
		id:      "cycle-" + strconv.Itoa(d.cycleSeq),
		seq:     d.cycleSeq,
		started: time.Now(),
		now:     now,
		log:     d.log,
	}
	c.status = plugin.NewStatus(d.version)
	c.status.Running = d.running
	c.status.LastCheckAt = now.Format(time.RFC3339)
	c.status.Details.TargetSSID = d.cfg.TargetSSID
	c.status.Details.LastLoginAt = d.lastLoginAt
	return c
}

func (c *cycle) attrs(phase string, attrs ...any) []any {
	base := []any{"cycle_id", c.id, "cycle_seq", c.seq, "phase", phase}
	return append(base, attrs...)
}

func (c *cycle) info(msg, phase string, attrs ...any) {
	c.log.Info(msg, c.attrs(phase, attrs...)...)
}

func (c *cycle) warn(msg, phase string, attrs ...any) {
	c.log.Warn(msg, c.attrs(phase, attrs...)...)
}

func (c *cycle) debug(msg, phase string, attrs ...any) {
	c.log.Debug(msg, c.attrs(phase, attrs...)...)
}

func (c *cycle) finish(d *Daemon) plugin.Status {
	if c.status.State == plugin.StateConnected {
		c.status.LastError = ""
	}
	d.logCycle(c)
	d.persist(c.status)
	return c.status
}

func (d *Daemon) logCycle(c *cycle) {
	status := c.status
	attrs := []any{
		"cycle_id", c.id,
		"cycle_seq", c.seq,
		"phase", "cycle_finished",
		"state", status.State,
		"running", status.Running,
		"internet_online", status.Details.InternetOnline,
		"on_target_network", status.Details.OnTargetNetwork,
		"duration_ms", durationMS(c.started),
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
