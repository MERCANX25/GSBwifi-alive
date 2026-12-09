package cli

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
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

func newCheckReport(cfg *config.Config) *checkReport {
	return &checkReport{
		Paths:       plugin.FromConfig(cfg.Paths),
		PortalState: string(portal.StatusDisconnected),
	}
}

// beginCheck logs the start line and returns a deferred completion logger.
func beginCheck(logger *slog.Logger, checkID string, cfg *config.Config, testLogin, testLogout bool, started time.Time, report *checkReport) func() {
	if logger == nil {
		return func() {}
	}
	logger.Info("check started",
		"check_id", checkID,
		"phase", "check_started",
		"test_login", testLogin,
		"test_logout", testLogout,
		"target_ssid_filter", cfg.TargetSSID != "",
		"log_level", cfg.LogLevel,
	)
	return func() {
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
			"duration_ms", time.Since(started).Milliseconds(),
		)
	}
}

func printCheck(w io.Writer, report *checkReport) {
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

func checkExitCode(report checkReport) int {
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
	// A detected portal without a session is "no connectivity yet", not a
	// failed login attempt.
	return exitDisconnect
}

func checkPhase(logger *slog.Logger, checkID, phase string, attrs ...any) {
	if logger == nil {
		return
	}
	base := []any{"check_id", checkID, "phase", phase}
	logger.Info("check phase", append(base, attrs...)...)
}
