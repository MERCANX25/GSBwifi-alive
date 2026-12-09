package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

func cmdLogout(args []string, stdout, stderr io.Writer) int {
	logoutStarted := time.Now()
	fs := newFlagSet("logout", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log seviyesi (debug, info, warn, error)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	cfg, err := loadValidConfig(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	if err := applyLogLevel(cfg, *logLevel); err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	logger, closeLog := openLoggerComponent(cfg, stderr, "logout")
	defer closeLog()
	warnPermissions(cfg, logger)
	logger.Info("logout requested", "phase", "logout_started")

	portalClient, err := portal.New(portalConfig(cfg))
	if err != nil {
		logger.Error("portal client could not be created",
			"phase", "portal_client_init",
			"error_code", string(portal.CodeHTTPError),
			"reason", "portal_client_init",
			"duration_ms", time.Since(logoutStarted).Milliseconds(),
		)
		return exitError
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := portalClient.Logout(ctx); err != nil {
		code := portal.CodeOf(err)
		logger.Error("logout failed",
			"phase", "logout",
			"error_code", code,
			"reason", portal.ReasonOf(err),
			"http_status", portal.HTTPStatusOf(err),
			"duration_ms", time.Since(logoutStarted).Milliseconds(),
			"portal_host", portalClient.LoginHost(),
		)
		fmt.Fprintf(stderr, "çıkış başarısız: %s\n", code)
		return exitError
	}
	logger.Info("logout request sent",
		"phase", "logout",
		"duration_ms", time.Since(logoutStarted).Milliseconds(),
		"portal_host", portalClient.LoginHost(),
	)
	fmt.Fprintln(stdout, "çıkış isteği gönderildi")

	// Update the persisted status only when no daemon owns it.
	if status, readErr := plugin.ReadStatus(cfg.Paths.StateDir); readErr == nil && !status.EffectiveRunning() {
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
	return exitOK
}
