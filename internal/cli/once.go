package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/daemon"
	"github.com/Mefamex/GSBwifi-alive/internal/netinfo"
	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

func cmdOnce(args []string, stdout, stderr io.Writer) int {
	onceStarted := time.Now()
	fs := newFlagSet("once", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log seviyesi (debug, info, warn, error)")
	asJSON := fs.Bool("json", false, "JSON durum yazdır")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	cfg, err := loadValidConfig(*configPath)
	if err != nil {
		if missingCredentials(err) && isInteractiveTerminal() && !*asJSON {
			fmt.Fprintln(stderr)
			fmt.Fprintln(stderr, "Kimlik bilgileri ayarlı değil; şimdi ayarlayalım.")
			if code := cmdConfig([]string{"set"}, stdout, stderr); code != exitOK {
				return code
			}
			cfg, err = loadValidConfig(*configPath)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return exitError
			}
		} else {
			fmt.Fprintln(stderr, err)
			if missingCredentials(err) {
				printCredentialHint(stderr, *configPath)
			}
			return exitError
		}
	}
	if err := applyLogLevel(cfg, *logLevel); err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}

	logger, closeLog := openLoggerComponent(cfg, stderr, "once")
	defer closeLog()
	warnPermissions(cfg, logger)
	logger.Info("once command starting",
		"phase", "cycle_started",
		"check_interval_seconds", int(cfg.CheckInterval/time.Second),
		"target_ssid_filter", cfg.TargetSSID != "",
		"log_level", cfg.LogLevel,
	)

	portalClient, err := portal.New(portalConfig(cfg))
	if err != nil {
		logger.Error("portal client could not be created",
			"phase", "portal_client_init",
			"error_code", string(portal.CodeHTTPError),
			"reason", "portal_client_init",
			"duration_ms", time.Since(onceStarted).Milliseconds(),
		)
		return exitError
	}
	skipStateWrite := false
	if pid, held := plugin.LockHeld(cfg.Paths.StateDir); held {
		skipStateWrite = true
		fmt.Fprintf(stderr, "uyarı: gsbwifi-alive zaten çalışıyor (pid %d); durum dosyası korunacak\n", pid)
	}

	runner, err := daemon.New(daemon.Options{
		Config:  cfg,
		Portal:  portalClient,
		SSID:    netinfo.Provider{},
		Logger:  logger,
		Version: version,
		Reload: func() (*config.Config, error) {
			return config.Load(config.LoadOptions{ConfigFile: *configPath})
		},
		SkipStateWrite: skipStateWrite,
	})
	if err != nil {
		logger.Error("daemon could not be created",
			"phase", "daemon_init",
			"error_code", string(portal.CodeHTTPError),
			"reason", "daemon_init",
			"duration_ms", time.Since(onceStarted).Milliseconds(),
		)
		return exitError
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	status := runner.Once(ctx)
	exitCode := statusExitCode(status)
	logger.Info("once command completed",
		"phase", "cycle_finished",
		"state", status.State,
		"error_code", status.LastError,
		"reason", valueOrDefault(status.LastError, "ok"),
		"internet_online", status.Details.InternetOnline,
		"on_target_network", status.Details.OnTargetNetwork,
		"current_ssid", status.Details.CurrentSSID,
		"duration_ms", time.Since(onceStarted).Milliseconds(),
		"exit_code", exitCode,
	)

	if *asJSON {
		if err := writeJSON(stdout, status); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
	} else {
		printStatus(stdout, status)
	}
	return exitCode
}
