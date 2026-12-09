package cli

import (
	"fmt"
	"io"
	"log/slog"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/logx"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

// verboseLogging mirrors the file log level to the console for this run.
var verboseLogging bool

// runtimeEnv holds the shared process prerequisites of run/once/logout.
type runtimeEnv struct {
	cfg    *config.Config
	log    *slog.Logger
	portal *portal.Portal
	close  func() error
}

// prepareOpts controls the shared configuration, logging, and portal setup.
type prepareOpts struct {
	configPath string
	logLevel   string
	component  string
	allowSetup bool
	stdout     io.Writer
	stderr     io.Writer
}

// prepare loads and validates configuration, offers interactive credential
// setup when allowed, opens the logger, and builds the portal client.
func prepare(o prepareOpts) (*runtimeEnv, int) {
	cfg, err := config.Load(config.LoadOptions{ConfigFile: o.configPath})
	if err != nil {
		fmt.Fprintln(o.stderr, err)
		return nil, exitError
	}
	if err := applyLogLevel(cfg, o.logLevel); err != nil {
		fmt.Fprintln(o.stderr, err)
		return nil, exitError
	}
	if code := ensureValidConfig(cfg, o); code != exitOK {
		return nil, code
	}
	cfg, code := reloadAfterSetup(cfg, o)
	if code != exitOK {
		return nil, code
	}
	if err := cfg.EnsureDirs(); err != nil {
		fmt.Fprintln(o.stderr, err)
		return nil, exitError
	}
	logger, closeLog := openComponentLogger(cfg, o.stderr, o.component)
	warnPermissions(cfg, logger)
	client, err := portal.New(portalConfig(cfg))
	if err != nil {
		logger.Error("portal client could not be created",
			"phase", "portal_client_init",
			"error_code", "config_error",
			"reason", "portal_client_init",
		)
		fmt.Fprintf(o.stderr, "portal istemcisi oluşturulamadı: %v\n", err)
		_ = closeLog()
		return nil, exitError
	}
	return &runtimeEnv{cfg: cfg, log: logger, portal: client, close: closeLog}, exitOK
}

func ensureValidConfig(cfg *config.Config, o prepareOpts) int {
	err := cfg.Validate()
	if err == nil {
		return exitOK
	}
	if !o.allowSetup || !missingCredentials(err) || !isInteractiveTerminal() {
		fmt.Fprintln(o.stderr, err)
		if missingCredentials(err) {
			printCredentialHint(o.stderr, o.configPath)
		}
		return exitError
	}
	fmt.Fprintln(o.stderr)
	fmt.Fprintln(o.stderr, "Kimlik bilgileri ayarlı değil; şimdi ayarlayalım.")
	return cmdConfig([]string{"set"}, o.stdout, o.stderr)
}

// reloadAfterSetup re-reads the configuration after `settings set` changed the
// .env file that the already-loaded cfg cannot see.
func reloadAfterSetup(cfg *config.Config, o prepareOpts) (*config.Config, int) {
	if cfg.Validate() == nil {
		return cfg, exitOK
	}
	reloaded, err := config.Load(config.LoadOptions{ConfigFile: o.configPath})
	if err != nil {
		fmt.Fprintln(o.stderr, err)
		return nil, exitError
	}
	if err := applyLogLevel(reloaded, o.logLevel); err != nil {
		fmt.Fprintln(o.stderr, err)
		return nil, exitError
	}
	if err := reloaded.Validate(); err != nil {
		fmt.Fprintln(o.stderr, err)
		return nil, exitError
	}
	return reloaded, exitOK
}

// prepareDiagnostics loads configuration for `check`, which reports an invalid
// config in its report instead of exiting before the probe.
func prepareDiagnostics(configPath, logLevel, component string, stderr io.Writer) (*config.Config, *slog.Logger, func() error) {
	cfg, err := config.Load(config.LoadOptions{ConfigFile: configPath})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return nil, nil, nil
	}
	if err := applyLogLevel(cfg, logLevel); err != nil {
		fmt.Fprintln(stderr, err)
		return nil, nil, nil
	}
	if err := cfg.EnsureDirs(); err != nil {
		return cfg, nil, nil
	}
	logger, closeLog := openComponentLogger(cfg, stderr, component)
	warnPermissions(cfg, logger)
	return cfg, logger, closeLog
}

func openComponentLogger(cfg *config.Config, stderr io.Writer, component string) (*slog.Logger, func() error) {
	level := logx.ParseLevel(cfg.LogLevel)
	logger, closeFn, err := logx.Setup(logx.SetupOptions{
		Dir:       cfg.Paths.LogDir,
		Version:   version,
		Component: component,
		Level:     level,
		AddSource: level <= slog.LevelDebug,
		Verbose:   verboseLogging,
		Stderr:    stderr,
	})
	if err != nil {
		fmt.Fprintf(stderr, "uyarı: dosya logu açılamadı: %v\n", err)
	}
	return logger, closeFn
}

func warnPermissions(cfg *config.Config, logger *slog.Logger) {
	for _, warning := range cfg.Warnings() {
		logger.Warn("configuration permissions", "warning", warning)
	}
}
