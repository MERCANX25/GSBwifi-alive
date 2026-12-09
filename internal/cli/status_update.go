package cli

import (
	"log/slog"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
)

// clearDisconnectedStatus updates the state file only when no daemon owns it.
func clearDisconnectedStatus(cfg *config.Config, logger *slog.Logger) {
	status, err := plugin.ReadStatus(cfg.Paths.StateDir)
	if err != nil || status.EffectiveRunning() {
		return
	}
	status.Running = false
	status.State = plugin.StateDisconnected
	status.Details.InternetOnline = false
	status.LastCheckAt = time.Now().Format(time.RFC3339)
	if err := plugin.WriteStatus(cfg.Paths.StateDir, status); err != nil {
		logger.Warn("status file could not be updated",
			"phase", "status_write",
			"error_code", "status_write",
			"reason", "io_error",
		)
	}
}
