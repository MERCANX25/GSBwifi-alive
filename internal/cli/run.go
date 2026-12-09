package cli

import (
	"context"
	"errors"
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

func cmdRun(args []string, stdout, stderr io.Writer) int {
	runStarted := time.Now()
	fs := newFlagSet("run", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log seviyesi (debug, info, warn, error)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	cfg, err := config.Load(config.LoadOptions{ConfigFile: *configPath})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	if err := applyLogLevel(cfg, *logLevel); err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	if err := cfg.Validate(); err != nil {
		if missingCredentials(err) && isInteractiveTerminal() {
			fmt.Fprintln(stderr)
			fmt.Fprintln(stderr, "Kimlik bilgileri ayarlı değil; şimdi ayarlayalım.")
			if code := cmdConfig([]string{"set"}, stdout, stderr); code != exitOK {
				return code
			}
			cfg, err = config.Load(config.LoadOptions{ConfigFile: *configPath})
			if err != nil {
				fmt.Fprintln(stderr, err)
				return exitError
			}
			if err := applyLogLevel(cfg, *logLevel); err != nil {
				fmt.Fprintln(stderr, err)
				return exitError
			}
			if err := cfg.Validate(); err != nil {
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
	if err := cfg.EnsureDirs(); err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}

	lock, lockErr := plugin.AcquireLock(cfg.Paths.StateDir)
	if lockErr != nil {
		var busy *plugin.AlreadyRunningError
		if errors.As(lockErr, &busy) {
			fmt.Fprintf(stderr, "%s. Durum için: gsbwifi-alive status\n", busy.Error())
		} else {
			fmt.Fprintln(stderr, lockErr)
		}
		return exitError
	}
	defer func() { _ = lock.Release() }()

	logger, closeLog := openLoggerComponent(cfg, stderr, "run")
	defer closeLog()
	warnPermissions(cfg, logger)
	logger.Info("run command starting",
		"phase", "run_started",
		"check_interval_seconds", int(cfg.CheckInterval/time.Second),
		"check_interval_ms", cfg.CheckInterval.Milliseconds(),
		"target_ssid_filter", cfg.TargetSSID != "",
		"target_ssid", cfg.TargetSSID,
		"log_level", cfg.LogLevel,
	)

	portalClient, err := portal.New(portalConfig(cfg))
	if err != nil {
		logger.Error("portal client could not be created",
			"phase", "portal_client_init",
			"error_code", string(portal.CodeHTTPError),
			"reason", "portal_client_init",
			"duration_ms", time.Since(runStarted).Milliseconds(),
		)
		return exitError
	}
	onCycle, onLoginStart := newRunProgress(stdout)
	runner, err := daemon.New(daemon.Options{
		Config:  cfg,
		Portal:  portalClient,
		SSID:    netinfo.Provider{},
		Logger:  logger,
		Version: version,
		Reload: func() (*config.Config, error) {
			return config.Load(config.LoadOptions{ConfigFile: *configPath})
		},
		OnCycle:      onCycle,
		OnLoginStart: onLoginStart,
	})
	if err != nil {
		logger.Error("daemon could not be created",
			"phase", "daemon_init",
			"error_code", string(portal.CodeHTTPError),
			"reason", "daemon_init",
			"duration_ms", time.Since(runStarted).Milliseconds(),
		)
		return exitError
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runErr := runner.Run(ctx)
	if runErr != nil {
		logger.Error("daemon stopped with error",
			"phase", "run_error",
			"error_code", string(portal.CodeHTTPError),
			"reason", "daemon_run_error",
			"duration_ms", time.Since(runStarted).Milliseconds(),
		)
		return exitError
	}
	logger.Info("run command returned",
		"phase", "run_returned",
		"duration_ms", time.Since(runStarted).Milliseconds(),
		"reason", "shutdown",
	)
	return exitOK
}

func portalHost(client any) string {
	if provider, ok := client.(interface{ LoginHost() string }); ok {
		return provider.LoginHost()
	}
	return ""
}
