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
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

func checkConfig(cfg *config.Config, report *checkReport, logger *slog.Logger, checkID string) {
	if err := cfg.Validate(); err != nil {
		report.ConfigError = err.Error()
		checkPhase(logger, checkID, "config",
			"ok", false,
			"error_code", "invalid_configuration",
			"reason", "invalid_configuration",
		)
		return
	}
	report.ConfigOK = true
	checkPhase(logger, checkID, "config", "ok", true)
}

func checkSSID(ctx context.Context, report *checkReport, logger *slog.Logger, checkID string) {
	started := time.Now()
	ssid, err := netinfo.DetectCurrentSSID(ctx)
	if err != nil {
		report.SSIDError = err.Error()
		checkPhase(logger, checkID, "ssid",
			"ok", false,
			"reason", "ssid_lookup_failed",
			"duration_ms", time.Since(started).Milliseconds(),
		)
		return
	}
	report.CurrentSSID = ssid
	checkPhase(logger, checkID, "ssid",
		"ok", true,
		"current_ssid", ssid,
		"duration_ms", time.Since(started).Milliseconds(),
	)
}

func checkPortal(ctx context.Context, cfg *config.Config, report *checkReport, logger *slog.Logger, checkID string) *portal.Portal {
	client, err := newPortalClient(portalConfig(cfg))
	if err != nil {
		report.ErrorCode = string(portal.CodeHTTPError)
		report.ConfigError = strings.TrimSpace(report.ConfigError + "\n" + err.Error())
		return nil
	}
	report.LoginHost = client.LoginHost()
	started := time.Now()
	result, checkErr := client.CheckInternet(ctx)
	report.PortalState = string(result.Status)
	report.InternetOnline = result.Status == portal.StatusConnected
	attrs := []any{
		"check_status", report.PortalState,
		"internet_online", report.InternetOnline,
		"portal_host", client.LoginHost(),
		"location_present", result.Location != "",
		"duration_ms", time.Since(started).Milliseconds(),
	}
	if checkErr != nil {
		report.ErrorCode = string(portal.CodeOf(checkErr))
		attrs = append(attrs,
			"error_code", report.ErrorCode,
			"reason", portal.ReasonOf(checkErr),
			"http_status", portal.HTTPStatusOf(checkErr),
		)
	}
	checkPhase(logger, checkID, "portal_check", attrs...)
	return client
}

func runTestLogin(ctx context.Context, client *portal.Portal, cfg *config.Config, report *checkReport, logger *slog.Logger, checkID string, stderr io.Writer) int {
	if !report.ConfigOK {
		fmt.Fprintln(stderr, "test-login için yapılandırma geçerli değil")
		return exitError
	}
	started := time.Now()
	err := client.Login(ctx, cfg.Credentials.TCKimlik, cfg.Credentials.Sifre)
	if err != nil {
		report.TestLogin = string(portal.CodeOf(err))
		checkPhase(logger, checkID, "test_login",
			"result", report.TestLogin,
			"error_code", report.TestLogin,
			"reason", portal.ReasonOf(err),
			"http_status", portal.HTTPStatusOf(err),
			"duration_ms", time.Since(started).Milliseconds(),
		)
		return exitOK
	}
	report.TestLogin = "ok"
	checkPhase(logger, checkID, "test_login", "result", "ok", "duration_ms", time.Since(started).Milliseconds())
	return exitOK
}

func runTestLogout(ctx context.Context, client *portal.Portal, report *checkReport, logger *slog.Logger, checkID string, stderr io.Writer) int {
	if !report.ConfigOK {
		fmt.Fprintln(stderr, "test-logout için yapılandırma geçerli değil")
		return exitError
	}
	started := time.Now()
	err := client.Logout(ctx)
	if err != nil {
		report.TestLogout = string(portal.CodeOf(err))
		checkPhase(logger, checkID, "test_logout",
			"result", report.TestLogout,
			"error_code", report.TestLogout,
			"reason", portal.ReasonOf(err),
			"http_status", portal.HTTPStatusOf(err),
			"duration_ms", time.Since(started).Milliseconds(),
		)
		return exitOK
	}
	report.TestLogout = "ok"
	checkPhase(logger, checkID, "test_logout", "result", "ok", "duration_ms", time.Since(started).Milliseconds())
	return exitOK
}
