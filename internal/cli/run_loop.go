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
)

// runDaemon builds the keep-alive daemon and blocks until the context ends.
func runDaemon(env *runtimeEnv, stdout, stderr io.Writer, configPath string, started time.Time) int {
	env.log.Info("run command starting",
		"phase", "run_started",
		"check_interval_seconds", int(env.cfg.CheckInterval/time.Second),
		"check_interval_ms", env.cfg.CheckInterval.Milliseconds(),
		"target_ssid_filter", env.cfg.TargetSSID != "",
		"target_ssid", env.cfg.TargetSSID,
		"log_level", env.cfg.LogLevel,
	)
	onCycle, onLoginStart := newRunProgress(stdout)
	runner, err := daemon.New(daemon.Options{
		Config:  env.cfg,
		Portal:  env.portal,
		SSID:    netinfo.Provider{},
		Logger:  env.log,
		Version: version,
		Reload: func() (*config.Config, error) {
			return config.Load(config.LoadOptions{ConfigFile: configPath})
		},
		OnCycle:      onCycle,
		OnLoginStart: onLoginStart,
	})
	if err != nil {
		env.log.Error("daemon could not be created",
			"phase", "daemon_init",
			"error_code", "config_error",
			"reason", "daemon_init",
			"duration_ms", time.Since(started).Milliseconds(),
		)
		fmt.Fprintf(stderr, "daemon oluşturulamadı: %v\n", err)
		return exitError
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runner.Run(ctx); err != nil {
		env.log.Error("daemon stopped with error",
			"phase", "run_error",
			"error_code", "daemon_run_error",
			"reason", "daemon_run_error",
			"duration_ms", time.Since(started).Milliseconds(),
		)
		return exitError
	}
	env.log.Info("run command returned",
		"phase", "run_returned",
		"duration_ms", time.Since(started).Milliseconds(),
		"reason", "shutdown",
	)
	return exitOK
}

// onceRun executes a single cycle and prints the result.
func onceRun(env *runtimeEnv, configPath string, asJSON bool, stdout, stderr io.Writer, started time.Time) int {
	skipStateWrite := false
	if pid, held := plugin.LockHeld(env.cfg.Paths.StateDir); held {
		skipStateWrite = true
		fmt.Fprintf(stderr, "uyarı: gsbwifi-alive zaten çalışıyor (pid %d); durum dosyası korunacak\n", pid)
	}
	runner, err := daemon.New(daemon.Options{
		Config:  env.cfg,
		Portal:  env.portal,
		SSID:    netinfo.Provider{},
		Logger:  env.log,
		Version: version,
		Reload: func() (*config.Config, error) {
			return config.Load(config.LoadOptions{ConfigFile: configPath})
		},
		SkipStateWrite: skipStateWrite,
	})
	if err != nil {
		env.log.Error("daemon could not be created",
			"phase", "daemon_init",
			"error_code", "config_error",
			"reason", "daemon_init",
			"duration_ms", time.Since(started).Milliseconds(),
		)
		fmt.Fprintf(stderr, "daemon oluşturulamadı: %v\n", err)
		return exitError
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	status := runner.Once(ctx)
	exitCode := statusExitCode(status)
	env.log.Info("once command completed",
		"phase", "cycle_finished",
		"state", status.State,
		"error_code", status.LastError,
		"reason", valueOrDefault(status.LastError, "ok"),
		"internet_online", status.Details.InternetOnline,
		"on_target_network", status.Details.OnTargetNetwork,
		"current_ssid", status.Details.CurrentSSID,
		"duration_ms", time.Since(started).Milliseconds(),
		"exit_code", exitCode,
	)
	if asJSON {
		if err := writeJSON(stdout, status); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
	} else {
		printStatus(stdout, status)
	}
	return exitCode
}
