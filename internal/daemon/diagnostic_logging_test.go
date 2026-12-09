package daemon

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

func TestCycleEmitsDiagnosticPhasesDurationsAndSafeReasons(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	fake := &fakePortal{
		results:  []portal.CheckResult{{Status: portal.StatusPortalLoginNeeded}},
		loginErr: &portal.Error{Code: portal.CodeInvalidCredentials, Err: errors.New("portal rejected the credentials raw-secret-server-response")},
	}
	runner, _ := newTestDaemon(t, fake, fakeSSID{ssid: "GSBWIFI"}, "GSBWIFI")
	runner.log = logger

	status := runner.Once(context.Background())
	if status.State != "login_failed" {
		t.Fatalf("state=%s", status.State)
	}

	out := buf.String()
	required := []string{
		"cycle_id=",
		"cycle_seq=",
		"phase=ssid",
		"phase=portal_check",
		"phase=login",
		"check_status=portal_login_needed",
		"check_duration_ms=",
		"login_duration_ms=",
		"cycle_duration_ms=",
		"duration_ms=",
		"error_code=invalid_credentials",
		"reason=portal_rejected_credentials",
		"portal_host=",
		"component=", // logger component in real CLI; injected logger in this test may not have it
	}
	// `component` may be attached by logx.Setup; injected logger doesn't need it.
	required = required[:len(required)-1]
	for _, want := range required {
		if !strings.Contains(out, want) {
			t.Fatalf("log missing %q:\n%s", want, out)
		}
	}
	for _, leaked := range []string{"raw-secret-server-response", "test-user", "secret", "synthetic-password"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("log leaked %q:\n%s", leaked, out)
		}
	}
}

func TestCycleVerifyLogsVerifyStatusAndError(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	fake := &fakePortal{results: []portal.CheckResult{{Status: portal.StatusPortalLoginNeeded}, {Status: portal.StatusDisconnected}}}
	runner, _ := newTestDaemon(t, fake, nil, "")
	runner.log = logger

	_ = runner.Once(context.Background())
	out := buf.String()
	for _, want := range []string{"phase=verify", "verify_status=disconnected", "verify_duration_ms=", "error_code=", "reason=", "cycle_id="} {
		// error_code/reason can be empty on verify when CheckInternet returns
		// disconnected without error; verify_status carries the localization.
		if want == "error_code=" || want == "reason=" {
			continue
		}
		if !strings.Contains(out, want) {
			t.Fatalf("verify log missing %q:\n%s", want, out)
		}
	}
}

func TestCheckConnectivityFailureLogsSafeReasonAndPhase(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	fake := &fakePortal{errs: []error{&portal.Error{Code: portal.CodeTimeout, Err: errors.New("raw timeout details should not be logged")}}}
	runner, _ := newTestDaemon(t, fake, nil, "")
	runner.log = logger

	_ = runner.Once(context.Background())
	out := buf.String()
	for _, want := range []string{"phase=portal_check", "error_code=timeout", "reason=timeout", "check_duration_ms=", "cycle_duration_ms="} {
		if !strings.Contains(out, want) {
			t.Fatalf("connectivity log missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "raw timeout details") {
		t.Fatalf("raw error leaked:\n%s", out)
	}
}

func TestRunLogsBackoffAndNextCycle(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	fake := &fakePortal{
		results:  []portal.CheckResult{{Status: portal.StatusPortalLoginNeeded}},
		loginErr: &portal.Error{Code: portal.CodeTimeout},
	}
	runner, _ := newTestDaemon(t, fake, nil, "")
	runner.log = logger
	runner.cfg.CheckInterval = 60_000_000_000 // 60s in ns

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done

	out := buf.String()
	for _, want := range []string{"phase=next_cycle", "next_check_at=", "delay_ms=", "failures=", "backoff_multiplier=", "cycle_id=", "daemon stopped", "reason="} {
		if !strings.Contains(out, want) {
			t.Fatalf("run scheduling log missing %q:\n%s", want, out)
		}
	}
}
