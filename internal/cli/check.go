package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/netinfo"
	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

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

// newPortalClient builds the portal client; tests replace it to inject a
// TLS test server.
var newPortalClient = portal.New

func cmdCheck(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("check", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log seviyesi (debug, info, warn, error)")
	asJSON := fs.Bool("json", false, "JSON raporu yazdır")
	testLogin := fs.Bool("test-login", false, "gerçek portal girişi dene")
	testLogout := fs.Bool("test-logout", false, "gerçek portal çıkışı dene")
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
	report := checkReport{Paths: plugin.FromConfig(cfg.Paths), PortalState: string(portal.StatusDisconnected)}

	checkStarted := time.Now()
	checkID := "check-1"
	var checkLogger *slog.Logger
	if err := cfg.EnsureDirs(); err == nil {
		logger, closeLog := openLoggerComponent(cfg, stderr, "check")
		checkLogger = logger
		defer closeLog()
		warnPermissions(cfg, logger)
		logger.Info("check started",
			"check_id", checkID,
			"phase", "check_started",
			"test_login", *testLogin,
			"test_logout", *testLogout,
			"target_ssid_filter", cfg.TargetSSID != "",
			"log_level", cfg.LogLevel,
		)
		defer func() {
			logger.Info("check completed",
				"check_id", checkID,
				"phase", "check_finished",
				"config_ok", report.ConfigOK,
				"portal_state", report.PortalState,
				"internet_online", report.InternetOnline,
				"error_code", report.ErrorCode,
				"test_login", report.TestLogin,
				"test_logout", report.TestLogout,
				"config_error", report.ConfigError != "",
				"ssid_error", report.SSIDError != "",
				"duration_ms", time.Since(checkStarted).Milliseconds(),
			)
		}()
	}

	if validateErr := cfg.Validate(); validateErr != nil {
		report.ConfigError = validateErr.Error()
		checkPhase(checkLogger, checkID, "config",
			"ok", false,
			"error_code", "invalid_configuration",
			"reason", "invalid_configuration",
		)
	} else {
		report.ConfigOK = true
		checkPhase(checkLogger, checkID, "config", "ok", true)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	ssidStarted := time.Now()
	if ssid, ssidErr := netinfo.DetectCurrentSSID(ctx); ssidErr != nil {
		report.SSIDError = ssidErr.Error()
		checkPhase(checkLogger, checkID, "ssid",
			"ok", false,
			"reason", "ssid_lookup_failed",
			"duration_ms", time.Since(ssidStarted).Milliseconds(),
		)
	} else {
		report.CurrentSSID = ssid
		checkPhase(checkLogger, checkID, "ssid",
			"ok", true,
			"current_ssid", ssid,
			"duration_ms", time.Since(ssidStarted).Milliseconds(),
		)
	}

	portalClient, portalErr := newPortalClient(portalConfig(cfg))
	if portalErr != nil {
		report.ErrorCode = string(portal.CodeHTTPError)
		report.ConfigError = strings.TrimSpace(report.ConfigError + "\n" + portalErr.Error())
	} else {
		report.LoginHost = portalClient.LoginHost()
		probeStarted := time.Now()
		result, checkErr := portalClient.CheckInternet(ctx)
		report.PortalState = string(result.Status)
		report.InternetOnline = result.Status == portal.StatusConnected
		checkAttrs := []any{
			"check_status", report.PortalState,
			"internet_online", report.InternetOnline,
			"portal_host", portalClient.LoginHost(),
			"location_present", result.Location != "",
			"duration_ms", time.Since(probeStarted).Milliseconds(),
		}
		if checkErr != nil {
			report.ErrorCode = string(portal.CodeOf(checkErr))
			checkAttrs = append(checkAttrs,
				"error_code", report.ErrorCode,
				"reason", portal.ReasonOf(checkErr),
				"http_status", portal.HTTPStatusOf(checkErr),
			)
		}
		checkPhase(checkLogger, checkID, "portal_check", checkAttrs...)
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
		loginStarted := time.Now()
		err := portalClient.Login(ctx, cfg.Credentials.TCKimlik, cfg.Credentials.Sifre)
		if err != nil {
			report.TestLogin = string(portal.CodeOf(err))
			checkPhase(checkLogger, checkID, "test_login",
				"result", report.TestLogin,
				"error_code", report.TestLogin,
				"reason", portal.ReasonOf(err),
				"http_status", portal.HTTPStatusOf(err),
				"duration_ms", time.Since(loginStarted).Milliseconds(),
			)
		} else {
			report.TestLogin = "ok"
			checkPhase(checkLogger, checkID, "test_login", "result", "ok", "duration_ms", time.Since(loginStarted).Milliseconds())
		}
	}
	if *testLogout {
		if !report.ConfigOK {
			fmt.Fprintln(stderr, "test-logout için yapılandırma geçerli değil")
			return exitError
		}
		logoutStarted := time.Now()
		err := portalClient.Logout(ctx)
		if err != nil {
			report.TestLogout = string(portal.CodeOf(err))
			checkPhase(checkLogger, checkID, "test_logout",
				"result", report.TestLogout,
				"error_code", report.TestLogout,
				"reason", portal.ReasonOf(err),
				"http_status", portal.HTTPStatusOf(err),
				"duration_ms", time.Since(logoutStarted).Milliseconds(),
			)
		} else {
			report.TestLogout = "ok"
			checkPhase(checkLogger, checkID, "test_logout", "result", "ok", "duration_ms", time.Since(logoutStarted).Milliseconds())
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
		// Portal detected but no session: this is "no connectivity yet", not
		// a failed login attempt.
		return exitDisconnect
	}
	return exitDisconnect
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
	fmt.Fprintf(w, "internet        %s\n", yesNo(report.InternetOnline))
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

func checkPhase(logger *slog.Logger, checkID, phase string, attrs ...any) {
	if logger == nil {
		return
	}
	base := []any{"check_id", checkID, "phase", phase}
	logger.Info("check phase", append(base, attrs...)...)
}
