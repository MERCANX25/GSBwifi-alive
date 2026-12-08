// Command gsbwifi-alive keeps a GSBWIFI captive-portal session alive.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/daemon"
	"github.com/Mefamex/GSBwifi-alive/internal/logx"
	"github.com/Mefamex/GSBwifi-alive/internal/netinfo"
	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

// version is overridden at release time via -ldflags "-X main.version=...".
var version = "0.1.1"

// Exit codes shared by the CLI and documented in README.
const (
	exitOK         = 0
	exitError      = 1
	exitLoginFail  = 2
	exitDisconnect = 3
)

func main() {
	code := run(os.Args[1:], os.Stdout, os.Stderr)
	maybePauseBeforeExit(os.Args[1:], code)
	os.Exit(code)
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		if isInteractiveTerminal() {
			return cmdInteractiveLaunch(stdout, stderr)
		}
		// No args + no terminal (piped/CI/desktop without TTY): keep safe default.
		printUsage(stdout)
		return exitOK
	}

	switch args[0] {
	case "help", "-h", "--help":
		printUsage(stdout)
		return exitOK
	case "version", "--version", "-V":
		fmt.Fprintf(stdout, "gsbwifi-alive %s\n", version)
		return exitOK
	}

	if strings.HasPrefix(args[0], "-") {
		return runLegacy(args, stdout, stderr)
	}

	switch args[0] {
	case "run":
		return cmdRun(args[1:], stdout, stderr)
	case "once":
		return cmdOnce(args[1:], stdout, stderr)
	case "status":
		return cmdStatus(args[1:], stdout, stderr)
	case "logout":
		return cmdLogout(args[1:], stdout, stderr)
	case "check":
		return cmdCheck(args[1:], stdout, stderr)
	case "paths":
		return cmdPaths(args[1:], stdout, stderr)
	case "logs":
		return cmdLogs(args[1:], stdout, stderr)
	case "config", "settings":
		if args[0] == "settings" && len(args[1:]) == 0 {
			return cmdConfig([]string{"show"}, stdout, stderr)
		}
		return cmdConfig(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "bilinmeyen komut: %s\n\n", args[0])
		printUsage(stderr)
		return exitError
	}
}

// runLegacy keeps the Python-era flags working as aliases.
func runLegacy(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gsbwifi-alive", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printUsage(stderr) }

	var daemonFlag, onceFlag, statusFlag, logoutFlag, versionFlag bool
	var configPath string
	fs.BoolVar(&daemonFlag, "daemon", false, "run as daemon")
	fs.BoolVar(&daemonFlag, "d", false, "run as daemon")
	fs.BoolVar(&onceFlag, "once", false, "run a single check")
	fs.BoolVar(&onceFlag, "o", false, "run a single check")
	fs.BoolVar(&statusFlag, "status", false, "show status")
	fs.BoolVar(&statusFlag, "s", false, "show status")
	fs.BoolVar(&logoutFlag, "logout", false, "log out")
	fs.BoolVar(&logoutFlag, "l", false, "log out")
	fs.BoolVar(&versionFlag, "version", false, "print version")
	fs.BoolVar(&versionFlag, "V", false, "print version")
	fs.StringVar(&configPath, "config", "", "path to config.yaml")
	fs.StringVar(&configPath, "c", "", "path to config.yaml")

	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if versionFlag {
		fmt.Fprintf(stdout, "gsbwifi-alive %s\n", version)
		return exitOK
	}

	subArgs := []string{}
	if configPath != "" {
		subArgs = append(subArgs, "--config", configPath)
	}
	switch {
	case statusFlag:
		return cmdStatus(subArgs, stdout, stderr)
	case logoutFlag:
		return cmdLogout(subArgs, stdout, stderr)
	case daemonFlag:
		return cmdRun(subArgs, stdout, stderr)
	case onceFlag:
		return cmdOnce(subArgs, stdout, stderr)
	default:
		// The Python client defaulted to a single check.
		return cmdOnce(subArgs, stdout, stderr)
	}
}

func cmdRun(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("run", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log level (debug, info, warn, error)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	cfg, err := config.Load(config.LoadOptions{ConfigFile: *configPath})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	if *logLevel != "" {
		cfg.LogLevel = *logLevel
	}
	if err := cfg.Validate(); err != nil {
		fmt.Fprintln(stderr, err)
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
			if *logLevel != "" {
				cfg.LogLevel = *logLevel
			}
			if err := cfg.Validate(); err != nil {
				fmt.Fprintln(stderr, err)
				return exitError
			}
		} else {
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

	logger, closeLog := openLoggerComponent(cfg, stderr, "run")
	defer closeLog()
	warnPermissions(cfg, logger)
	logger.Info("run command starting", "check_interval_seconds", int(cfg.CheckInterval/time.Second), "target_ssid_filter", cfg.TargetSSID != "")

	portalClient, err := portal.New(portalConfig(cfg))
	if err != nil {
		logger.Error("portal client could not be created", "error", err)
		return exitError
	}
	runner, err := daemon.New(daemon.Options{
		Config:  cfg,
		Portal:  portalClient,
		SSID:    netinfo.Provider{},
		Logger:  logger,
		Version: version,
	})
	if err != nil {
		logger.Error("daemon could not be created", "error", err)
		return exitError
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := runner.Run(ctx); err != nil {
		logger.Error("daemon stopped with error", "error", err)
		return exitError
	}
	return exitOK
}

func cmdOnce(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("once", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log level (debug, info, warn, error)")
	asJSON := fs.Bool("json", false, "print JSON status")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	cfg, err := loadValidConfig(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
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
			if missingCredentials(err) {
				printCredentialHint(stderr, *configPath)
			}
			return exitError
		}
	}
	if *logLevel != "" {
		cfg.LogLevel = *logLevel
	}

	logger, closeLog := openLoggerComponent(cfg, stderr, "once")
	defer closeLog()
	warnPermissions(cfg, logger)
	logger.Info("once command starting")

	portalClient, err := portal.New(portalConfig(cfg))
	if err != nil {
		logger.Error("portal client could not be created", "error", err)
		return exitError
	}
	runner, err := daemon.New(daemon.Options{
		Config:  cfg,
		Portal:  portalClient,
		SSID:    netinfo.Provider{},
		Logger:  logger,
		Version: version,
	})
	if err != nil {
		logger.Error("daemon could not be created", "error", err)
		return exitError
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	status := runner.Once(ctx)

	if *asJSON {
		if err := writeJSON(stdout, status); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
	} else {
		printStatus(stdout, status)
	}
	return statusExitCode(status)
}

func cmdStatus(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("status", stderr)
	configPath := addConfigFlag(fs)
	asJSON := fs.Bool("json", false, "print JSON status")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}

	status, err := plugin.ReadStatus(paths.StateDir)
	if err != nil {
		if !errors.Is(err, plugin.ErrNoState) {
			fmt.Fprintln(stderr, err)
			return exitError
		}
		status = plugin.NewStatus(version)
		status.Details.PID = 0
	}
	if status.SchemaVersion == 0 {
		status.SchemaVersion = plugin.SchemaVersion
	}
	if status.Version == "" {
		status.Version = version
	}
	if status.State == "" {
		status.State = plugin.StateDisconnected
	}
	if status.Details.OS == "" {
		status.Details.OS = runtime.GOOS
	}
	if status.Details.Arch == "" {
		status.Details.Arch = runtime.GOARCH
	}
	status.Running = status.EffectiveRunning()

	if *asJSON {
		if err := writeJSON(stdout, status); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
		return exitOK
	}
	printStatus(stdout, status)
	return exitOK
}

func cmdLogout(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("logout", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log level (debug, info, warn, error)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	cfg, err := loadValidConfig(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	if *logLevel != "" {
		cfg.LogLevel = *logLevel
	}
	logger, closeLog := openLoggerComponent(cfg, stderr, "logout")
	defer closeLog()
	warnPermissions(cfg, logger)
	logger.Info("logout requested")

	portalClient, err := portal.New(portalConfig(cfg))
	if err != nil {
		logger.Error("portal client could not be created", "error", err)
		return exitError
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := portalClient.Logout(ctx); err != nil {
		code := portal.CodeOf(err)
		logger.Error("logout failed", "error_code", code)
		fmt.Fprintf(stderr, "çıkış başarısız: %s\n", code)
		return exitError
	}
	logger.Info("logout request sent")
	fmt.Fprintln(stdout, "çıkış isteği gönderildi")

	// Update the persisted status only when no daemon owns it.
	if status, readErr := plugin.ReadStatus(cfg.Paths.StateDir); readErr == nil && !status.EffectiveRunning() {
		status.Running = false
		status.State = plugin.StateDisconnected
		status.Details.InternetOnline = false
		status.LastCheckAt = time.Now().Format(time.RFC3339)
		if err := plugin.WriteStatus(cfg.Paths.StateDir, status); err != nil {
			logger.Warn("status file could not be updated", "error", err)
		}
	}
	return exitOK
}

type checkReport struct {
	Paths          plugin.Paths `json:"paths"`
	ConfigOK       bool         `json:"config_ok"`
	ConfigError    string       `json:"config_error,omitempty"`
	LoginHost      string       `json:"login_host,omitempty"`
	CurrentSSID    string       `json:"current_ssid,omitempty"`
	SSIDError      string       `json:"ssid_error,omitempty"`
	InternetOnline bool         `json:"internet_online"`
	PortalState    string       `json:"portal_state"`
	ErrorCode      string       `json:"error_code,omitempty"`
	TestLogin      string       `json:"test_login,omitempty"`
	TestLogout     string       `json:"test_logout,omitempty"`
}

func cmdCheck(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("check", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log level (debug, info, warn, error)")
	asJSON := fs.Bool("json", false, "print JSON report")
	testLogin := fs.Bool("test-login", false, "attempt a real portal login")
	testLogout := fs.Bool("test-logout", false, "attempt a real portal logout")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	cfg, err := config.Load(config.LoadOptions{ConfigFile: *configPath})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	if *logLevel != "" {
		cfg.LogLevel = *logLevel
	}
	report := checkReport{Paths: plugin.FromConfig(cfg.Paths), PortalState: string(portal.StatusDisconnected)}

	started := time.Now()
	if err := cfg.EnsureDirs(); err == nil {
		logger, closeLog := openLoggerComponent(cfg, stderr, "check")
		defer closeLog()
		warnPermissions(cfg, logger)
		logger.Debug("check started", "test_login", *testLogin, "test_logout", *testLogout)
		defer func() {
			logger.Info("check completed",
				"config_ok", report.ConfigOK,
				"portal_state", report.PortalState,
				"internet_online", report.InternetOnline,
				"error_code", report.ErrorCode,
				"test_login", report.TestLogin,
				"test_logout", report.TestLogout,
				"duration_ms", time.Since(started).Milliseconds(),
			)
		}()
	}

	if validateErr := cfg.Validate(); validateErr != nil {
		report.ConfigError = validateErr.Error()
	} else {
		report.ConfigOK = true
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if ssid, ssidErr := netinfo.DetectCurrentSSID(ctx); ssidErr != nil {
		report.SSIDError = ssidErr.Error()
	} else {
		report.CurrentSSID = ssid
	}

	portalClient, portalErr := portal.New(portalConfig(cfg))
	if portalErr != nil {
		report.ErrorCode = string(portal.CodeHTTPError)
		report.ConfigError = strings.TrimSpace(report.ConfigError + "\n" + portalErr.Error())
	} else {
		report.LoginHost = portalClient.LoginHost()
		result, checkErr := portalClient.CheckInternet(ctx)
		report.PortalState = string(result.Status)
		report.InternetOnline = result.Status == portal.StatusConnected
		if checkErr != nil {
			report.ErrorCode = string(portal.CodeOf(checkErr))
		}
	}

	if (*testLogin || *testLogout) && portalClient == nil {
		fmt.Fprintln(stderr, "portal istemcisi oluşturulamadığı için test isteği yapılamadı")
		return exitError
	}
	if *testLogin {
		if !report.ConfigOK {
			fmt.Fprintln(stderr, "test-login için yapılandırma geçerli değil")
			return exitError
		}
		err := portalClient.Login(ctx, cfg.Credentials.TCKimlik, cfg.Credentials.Sifre)
		if err != nil {
			report.TestLogin = string(portal.CodeOf(err))
		} else {
			report.TestLogin = "ok"
		}
	}
	if *testLogout {
		if !report.ConfigOK {
			fmt.Fprintln(stderr, "test-logout için yapılandırma geçerli değil")
			return exitError
		}
		err := portalClient.Logout(ctx)
		if err != nil {
			report.TestLogout = string(portal.CodeOf(err))
		} else {
			report.TestLogout = "ok"
		}
	}

	if *asJSON {
		if err := writeJSON(stdout, report); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
	} else {
		printCheck(stdout, report)
	}

	if report.TestLogin != "" && report.TestLogin != "ok" {
		return exitLoginFail
	}
	if report.TestLogout != "" && report.TestLogout != "ok" {
		return exitError
	}
	if report.TestLogin == "ok" || report.TestLogout == "ok" {
		return exitOK
	}
	if report.InternetOnline {
		return exitOK
	}
	if report.PortalState == string(portal.StatusPortalLoginNeeded) {
		return exitLoginFail
	}
	return exitDisconnect
}

func cmdPaths(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("paths", stderr)
	configPath := addConfigFlag(fs)
	asJSON := fs.Bool("json", false, "print JSON paths")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	public := plugin.FromConfig(paths)

	if *asJSON {
		if err := writeJSON(stdout, public); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
		return exitOK
	}
	fmt.Fprintf(stdout, "config_dir   %s\n", public.ConfigDir)
	fmt.Fprintf(stdout, "config_file  %s\n", public.ConfigFile)
	fmt.Fprintf(stdout, "env_file     %s\n", public.EnvFile)
	fmt.Fprintf(stdout, "state_dir    %s\n", public.StateDir)
	fmt.Fprintf(stdout, "log_dir      %s\n", public.LogDir)
	fmt.Fprintf(stdout, ".env         %s\n", existsLabel(public.EnvFile))
	fmt.Fprintf(stdout, "config.yaml  %s\n", existsLabel(public.ConfigFile))
	return exitOK
}

func cmdLogs(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("logs", stderr)
	configPath := addConfigFlag(fs)
	export := fs.Bool("export", false, "create an anonymised support bundle")
	redactLevel := fs.String("redact-level", logx.RedactStandard, "standard or strict")
	outPath := fs.String("out", "", "output file for --export")
	yes := fs.Bool("yes", false, "skip the export confirmation prompt")
	tail := fs.Int("tail", 20, "number of log lines to print")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	cfg, loadErr := config.Load(config.LoadOptions{ConfigFile: *configPath})
	if loadErr != nil {
		// Broken configuration must not prevent reading logs or building a
		// support bundle.
		fmt.Fprintf(stderr, "uyarı: yapılandırma okunamadı: %v\n", loadErr)
		cfg = config.Defaults()
		cfg.Paths = paths
	}

	if !*export {
		fmt.Fprintf(stdout, "log_dir: %s\n\n", paths.LogDir)
		lines, err := tailLogLines(filepath.Join(paths.LogDir, logx.LogFileName), *tail)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				fmt.Fprintln(stdout, "(henüz log dosyası yok)")
				return exitOK
			}
			fmt.Fprintln(stderr, err)
			return exitError
		}
		for _, line := range lines {
			fmt.Fprintln(stdout, line)
		}
		return exitOK
	}

	summary := exportSummary(cfg, paths)
	literals := exportLiterals(cfg)
	created, err := logx.Export(logx.ExportOptions{
		LogDir:   paths.LogDir,
		OutPath:  *outPath,
		Level:    *redactLevel,
		Yes:      *yes,
		Summary:  summary,
		Secrets:  cfg.Secrets(),
		Literals: literals,
		Stdin:    os.Stdin,
		Stdout:   stdout,
	})
	if err != nil {
		if errors.Is(err, logx.ErrNotConfirmed) {
			fmt.Fprintln(stderr, "dışa aktarma iptal edildi")
			return exitError
		}
		fmt.Fprintln(stderr, err)
		return exitError
	}
	fmt.Fprintf(stdout, "\npaket oluşturuldu: %s\n", created)
	return exitOK
}

func exportSummary(cfg *config.Config, paths config.Paths) string {
	var b strings.Builder
	fmt.Fprintf(&b, "version: %s\ngo: %s\nos: %s\narch: %s\n", version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "config_dir: %s\nstate_dir: %s\nlog_dir: %s\n", paths.ConfigDir, paths.StateDir, paths.LogDir)
	fmt.Fprintf(&b, "check_interval_seconds: %d\ntarget_ssid_filter: %t\nlog_level: %s\n", int(cfg.CheckInterval/time.Second), cfg.TargetSSID != "", cfg.LogLevel)
	fmt.Fprintf(&b, "login_url: %s\nlogout_url: %s\ntest_url: %s\n", cfg.Portal.LoginURL, cfg.Portal.LogoutURL, cfg.Portal.TestURL)
	fmt.Fprintf(&b, "username_field: %s\npassword_field: %s\n", cfg.Portal.UsernameField, cfg.Portal.PasswordField)
	fmt.Fprintf(&b, "success_text: %s\n", cfg.Portal.SuccessText)
	if status, err := plugin.ReadStatus(paths.StateDir); err == nil {
		fmt.Fprintf(&b, "state: %s\nlast_error: %s\nlast_check_at: %s\n", status.State, status.LastError, status.LastCheckAt)
	}
	return b.String()
}

func exportLiterals(cfg *config.Config) []logx.Literal {
	var literals []logx.Literal
	if hostname, err := os.Hostname(); err == nil {
		literals = append(literals, logx.Literal{Kind: "hostname", Value: hostname})
	}
	if current, err := user.Current(); err == nil {
		literals = append(literals, logx.Literal{Kind: "user", Value: current.Username})
		if current.Username != "" {
			literals = append(literals, logx.Literal{Kind: "user", Value: filepath.Base(current.Username)})
		}
	}
	if name := os.Getenv("USER"); name != "" {
		literals = append(literals, logx.Literal{Kind: "user", Value: name})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if ssid, err := netinfo.DetectCurrentSSID(ctx); err == nil {
		literals = append(literals, logx.Literal{Kind: "ssid", Value: ssid})
	}
	if cfg.TargetSSID != "" {
		literals = append(literals, logx.Literal{Kind: "ssid", Value: cfg.TargetSSID})
	}
	return literals
}

func tailLogLines(path string, count int) ([]string, error) {
	if count <= 0 {
		count = 20
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return lines, nil
}

func loadValidConfig(configPath string) (*config.Config, error) {
	cfg, err := config.Load(config.LoadOptions{ConfigFile: configPath})
	if err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if err := cfg.EnsureDirs(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func resolvePaths(configPath string) (config.Paths, error) {
	if configPath == "" {
		configPath = os.Getenv("GSBWIFI_CONFIG")
	}
	return config.ResolvePaths(configPath)
}

func portalConfig(cfg *config.Config) portal.Config {
	return portal.Config{
		LoginURL:      cfg.Portal.LoginURL,
		LogoutURL:     cfg.Portal.LogoutURL,
		TestURL:       cfg.Portal.TestURL,
		UsernameField: cfg.Portal.UsernameField,
		PasswordField: cfg.Portal.PasswordField,
		SuccessText:   cfg.Portal.SuccessText,
		Timeout:       15 * time.Second,
	}
}

func openLogger(cfg *config.Config, stderr io.Writer) (*slog.Logger, func() error) {
	return openLoggerComponent(cfg, stderr, "")
}

func openLoggerComponent(cfg *config.Config, stderr io.Writer, component string) (*slog.Logger, func() error) {
	level := logx.ParseLevel(cfg.LogLevel)
	logger, closeFn, err := logx.Setup(logx.SetupOptions{
		Dir:       cfg.Paths.LogDir,
		Version:   version,
		Component: component,
		Level:     level,
		AddSource: level <= slog.LevelDebug,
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

func statusExitCode(status plugin.Status) int {
	switch status.State {
	case plugin.StateConnected:
		return exitOK
	case plugin.StateCaptchaRequired, plugin.StateLoginFailed:
		return exitLoginFail
	default:
		return exitDisconnect
	}
}

func writeJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func printStatus(w io.Writer, status plugin.Status) {
	internet := "hayır"
	if status.Details.InternetOnline {
		internet = "evet"
	}
	running := "hayır"
	if status.Running {
		running = "evet"
	}
	target := status.Details.TargetSSID
	if target == "" {
		target = "(filtre yok)"
	}
	lastError := status.LastError
	if lastError == "" {
		lastError = "-"
	}
	fmt.Fprintf(w, "durum          %s\n", status.State)
	fmt.Fprintf(w, "çalışıyor      %s (pid %d)\n", running, status.Details.PID)
	fmt.Fprintf(w, "son kontrol    %s\n", orDash(status.LastCheckAt))
	fmt.Fprintf(w, "ssid           %s (hedef: %s)\n", orDash(status.Details.CurrentSSID), target)
	fmt.Fprintf(w, "internet       %s\n", internet)
	fmt.Fprintf(w, "son giriş      %s\n", orDash(status.Details.LastLoginAt))
	fmt.Fprintf(w, "son hata       %s\n", lastError)
}

func printCheck(w io.Writer, report checkReport) {
	configState := "geçerli"
	if !report.ConfigOK {
		configState = "geçersiz"
	}
	fmt.Fprintf(w, "yapılandırma    %s\n", configState)
	if report.ConfigError != "" {
		fmt.Fprintf(w, "  %s\n", strings.ReplaceAll(report.ConfigError, "\n", "\n  "))
	}
	fmt.Fprintf(w, "config_dir      %s\n", report.Paths.ConfigDir)
	fmt.Fprintf(w, "login_host      %s\n", orDash(report.LoginHost))
	fmt.Fprintf(w, "ssid            %s\n", orDash(report.CurrentSSID))
	if report.SSIDError != "" {
		fmt.Fprintf(w, "ssid_error      %s\n", report.SSIDError)
	}
	fmt.Fprintf(w, "portal          %s\n", report.PortalState)
	fmt.Fprintf(w, "internet        %t\n", report.InternetOnline)
	if report.ErrorCode != "" {
		fmt.Fprintf(w, "error_code      %s\n", report.ErrorCode)
	}
	if report.TestLogin != "" {
		fmt.Fprintf(w, "test_login      %s\n", report.TestLogin)
	}
	if report.TestLogout != "" {
		fmt.Fprintf(w, "test_logout     %s\n", report.TestLogout)
	}
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}

func existsLabel(path string) string {
	if path == "" {
		return "(yok)"
	}
	if _, err := os.Stat(path); err == nil {
		return "var"
	}
	return "yok"
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "kullanım: gsbwifi-alive %s [seçenekler]\n", name)
		fs.PrintDefaults()
	}
	return fs
}

func addConfigFlag(fs *flag.FlagSet) *string {
	path := new(string)
	fs.StringVar(path, "config", "", "config.yaml yolu")
	fs.StringVar(path, "c", "", "config.yaml yolu (kısa)")
	return path
}

func flagExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	return exitError
}

func cmdInteractiveLaunch(stdout, stderr io.Writer) int {
	fmt.Fprintln(stdout, "gsbwifi-alive "+version)
	fmt.Fprintln(stdout)

	paths, err := resolvePaths("")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	cfg, loadErr := config.Load(config.LoadOptions{})
	if loadErr == nil {
		if err := cfg.Validate(); err == nil {
			fmt.Fprintf(stdout, "Ayarlar hazır: %s\n", paths.EnvFile)
			fmt.Fprintln(stdout, "Tek kontrol çalıştırılıyor... (sürekli çalışma için: gsbwifi-alive run)")
			fmt.Fprintln(stdout)
			return cmdOnce(nil, stdout, stderr)
		}
		if missingCredentials(loadErr) || missingCredentials(cfg.Validate()) {
			fmt.Fprintln(stdout, "İlk kurulum: TC Kimlik No ve şifre gerekli.")
			fmt.Fprintf(stdout, "Ayar dosyası: %s\n\n", paths.EnvFile)
			if code := cmdConfig([]string{"set"}, stdout, stderr); code != exitOK {
				return code
			}
			fmt.Fprintln(stdout)
			fmt.Fprintln(stdout, "Kurulum tamam. Tek kontrol çalıştırılıyor...")
			fmt.Fprintln(stdout, "Sürekli çalışma için: gsbwifi-alive run")
			fmt.Fprintln(stdout)
			return cmdOnce(nil, stdout, stderr)
		}
		fmt.Fprintln(stderr, loadErr)
		printCredentialHint(stderr, "")
		return exitError
	}

	// Config exists but couldn't be loaded (parse error etc.) - show it.
	fmt.Fprintln(stderr, loadErr)
	return exitError
}

func missingCredentials(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "GSBWIFI_TC_KIMLIK") || strings.Contains(msg, "GSBWIFI_SIFRE")
}

func printCredentialHint(w io.Writer, configPath string) {
	if configPath != "" {
		// explicit config; hint still useful
	}
	fmt.Fprintln(w, "İpucu: kimlik bilgilerini ayarlamak için: gsbwifi-alive settings set")
}

func isInteractiveTerminal() bool {
	return stdinIsTerminal() && stdoutIsTerminal()
}

func stdoutIsTerminal() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func maybePauseBeforeExit(args []string, code int) {
	// No-args launch: keep a console window open when it would otherwise vanish.
	// - Windows: pause when this process is the only one attached to its console
	//   (typical Explorer double-click). Safe no-op in real terminals.
	// - Other OS: no reliable generic detector; terminals exit normally.
	if len(args) != 0 {
		return
	}
	if !shouldPauseOnExit() {
		return
	}
	fmt.Fprintln(os.Stderr)
	fmt.Fprint(os.Stderr, "Kapatmak için Enter'a basın...")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	_ = code
}

// shouldPauseOnExit returns true when the process was likely started by a
// desktop double-click (no args) and exiting would immediately close the
// visible console window. On Windows this detects a console owned only by
// this process. On other platforms we only pause when attached to an
// interactive terminal.
func shouldPauseOnExit() bool {
	if !stdinIsTerminal() {
		return false
	}
	if runtime.GOOS == "windows" {
		// Double-click from Explorer usually leaves only this process attached
		// to the console. Pause so the window doesn't close immediately.
		return launchedFromExplorer()
	}
	// Linux/macOS: terminals should exit normally.
	return false
}
func printUsage(w io.Writer) {
	fmt.Fprintf(w, `gsbwifi-alive %s — GSBWIFI captive portal oturum koruyucu

Kullanım:
  gsbwifi-alive <komut> [seçenekler]

Komutlar:
  run        Arka planda sürekli çalış (önerilen: systemd user service)
  once       Tek kontrol yap ve çık
  status     Son durumu göster (--json: wifiSentinel/NerveDispatch sözleşmesi)
  logout     Portaldan çıkış yap (test)
  check      Canlı teşhis (--test-login, --test-logout, --json)
  paths      Platform standardı yolları göster (--json)
  logs       Son logları göster; --export ile anonim destek paketi üret
  config     Kimlik bilgisi (.env) ayarla/göster (set, show, path)
  settings   Ayarları göster (config show için kısa yol)
  version    Sürümü yazdır
  help       Bu metni göster

Seçenekler (ilgili komutlarda):
  --config <dosya>      config.yaml yolu (veya GSBWIFI_CONFIG)
  --log-level <seviye>  debug | info | warn | error (run/once/check/logout)
  --json                Makine okunabilir JSON çıktı (status/check/paths/once)
  logs --tail N         Son N log satırını göster (varsayılan 20)
  logs --export         Anonim destek paketi (.zip) üret
  logs --redact-level   standard | strict
  logs --out <dosya>    Export çıktı yolu
  logs --yes            Export onay sorusunu atla

Eski Python bayrakları (alias): --daemon/-d, --once/-o, --status/-s,
--logout/-l, --config/-c, --version/-V

Örnekler:
  gsbwifi-alive settings set            # TC/şifreyi sorar ve kaydeder
  gsbwifi-alive settings                # ayar durumunu gösterir (maskeli)
  gsbwifi-alive once
  gsbwifi-alive run --config ~/.config/gsbwifi-alive/config.yaml
  gsbwifi-alive status --json
  gsbwifi-alive check --test-login
  gsbwifi-alive logs --export --redact-level standard

Kimlik bilgileri yalnızca config_dir/.env dosyasından veya GSBWIFI_*
ortam değişkenlerinden okunur; çalışma dizinindeki .env yok sayılır.
`, version)
}
