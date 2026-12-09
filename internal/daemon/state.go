package daemon

import (
	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
)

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
