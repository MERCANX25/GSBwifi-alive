package cli

import (
	"context"
	"fmt"
	"io"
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
	if err := applyLogLevel(cfg, *logLevel); err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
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
