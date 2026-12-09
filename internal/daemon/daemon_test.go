package daemon

import (
	"context"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

type fakePortal struct {
	results   []portal.CheckResult
	errs      []error
	constant  *portal.CheckResult
	loginErr  error
	checkCall atomic.Int32
	loginCall atomic.Int32
}

func (f *fakePortal) CheckInternet(context.Context) (portal.CheckResult, error) {
	index := int(f.checkCall.Add(1)) - 1
	if index < len(f.errs) && f.errs[index] != nil {
		return portal.CheckResult{Status: portal.StatusDisconnected}, f.errs[index]
	}
	if index < len(f.results) {
		return f.results[index], nil
	}
	if f.constant != nil {
		return *f.constant, nil
	}
	return portal.CheckResult{Status: portal.StatusConnected}, nil
}

func (f *fakePortal) Login(context.Context, string, string) error {
	f.loginCall.Add(1)
	return f.loginErr
}

type fakeSSID struct {
	ssid string
	err  error
}

func (f fakeSSID) CurrentSSID(context.Context) (string, error) {
	return f.ssid, f.err
}

func newTestDaemon(t *testing.T, fake *fakePortal, ssid SSIDProvider, target string) (*Daemon, config.Paths) {
	t.Helper()
	paths := config.NewPathsFor(t.TempDir())
	cfg := config.Defaults()
	cfg.Paths = paths
	cfg.TargetSSID = target
	cfg.Credentials = config.Credentials{TCKimlik: "test-user", Sifre: "secret"}
	runner, err := New(Options{Config: cfg, Portal: fake, SSID: ssid, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return runner, paths
}

func TestOnceConnected(t *testing.T) {
	fake := &fakePortal{}
	runner, paths := newTestDaemon(t, fake, nil, "")

	status := runner.Once(context.Background())
	if status.State != plugin.StateConnected || !status.Details.InternetOnline {
		t.Fatalf("unexpected status %+v", status)
	}
	if status.Running {
		t.Fatal("once must leave running=false")
	}
	if fake.loginCall.Load() != 0 {
		t.Fatal("login must not be attempted when online")
	}

	persisted, err := plugin.ReadStatus(paths.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.State != plugin.StateConnected || persisted.Running {
		t.Fatalf("unexpected persisted status %+v", persisted)
	}
}

func TestOnceLogsInWhenPortalNeeded(t *testing.T) {
	fake := &fakePortal{results: []portal.CheckResult{
		{Status: portal.StatusPortalLoginNeeded},
		{Status: portal.StatusConnected},
	}}
	runner, _ := newTestDaemon(t, fake, nil, "")

	status := runner.Once(context.Background())
	if status.State != plugin.StateConnected {
		t.Fatalf("unexpected state %s (%s)", status.State, status.LastError)
	}
	if fake.loginCall.Load() != 1 {
		t.Fatalf("expected one login attempt, got %d", fake.loginCall.Load())
	}
	if status.Details.LastLoginAt == "" {
		t.Fatal("last_login_at must be set")
	}
}

func TestOnceCaptchaBacksOff(t *testing.T) {
	fake := &fakePortal{
		results:  []portal.CheckResult{{Status: portal.StatusPortalLoginNeeded}},
		loginErr: &portal.Error{Code: portal.CodeCaptchaRequired},
	}
	runner, paths := newTestDaemon(t, fake, nil, "")

	status := runner.Once(context.Background())
	if status.State != plugin.StateCaptchaRequired {
		t.Fatalf("unexpected state %s", status.State)
	}
	if status.LastError != string(portal.CodeCaptchaRequired) {
		t.Fatalf("unexpected last_error %s", status.LastError)
	}
	if got := runner.nextDelay(status.State); got <= runner.cfg.CheckInterval {
		t.Fatalf("captcha must increase the delay, got %v", got)
	}

	persisted, err := plugin.ReadStatus(paths.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.LastError != string(portal.CodeCaptchaRequired) {
		t.Fatalf("unexpected persisted error %s", persisted.LastError)
	}
}

func TestOnceTargetSSDMismatchSkipsPortal(t *testing.T) {
	fake := &fakePortal{}
	runner, _ := newTestDaemon(t, fake, fakeSSID{ssid: "OTHER"}, "GSBWIFI")

	status := runner.Once(context.Background())
	if status.State != plugin.StateDisconnected {
		t.Fatalf("unexpected state %s", status.State)
	}
	if status.Details.OnTargetNetwork {
		t.Fatal("must not be on target network")
	}
	if fake.checkCall.Load() != 0 {
		t.Fatal("portal must not be probed off the target network")
	}
}

func TestOnceOffline(t *testing.T) {
	fake := &fakePortal{errs: []error{&portal.Error{Code: portal.CodeTimeout}}}
	runner, _ := newTestDaemon(t, fake, nil, "")

	status := runner.Once(context.Background())
	if status.State != plugin.StateDisconnected || status.LastError != string(portal.CodeTimeout) {
		t.Fatalf("unexpected status %+v", status)
	}
}

func TestRunShutsDownGracefully(t *testing.T) {
	fake := &fakePortal{}
	runner, paths := newTestDaemon(t, fake, nil, "")
	runner.cfg.CheckInterval = 60 * time.Second

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if fake.checkCall.Load() > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if fake.checkCall.Load() == 0 {
		t.Fatal("run did not perform an initial cycle")
	}
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("run did not stop after context cancellation")
	}

	persisted, err := plugin.ReadStatus(paths.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Running {
		t.Fatal("final status must be marked not running")
	}
}

func TestStateFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions")
	}
	fake := &fakePortal{}
	runner, paths := newTestDaemon(t, fake, nil, "")
	runner.Once(context.Background())

	info, err := os.Stat(plugin.StatusPath(paths.StateDir))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("state.json must be 0600, got %04o", info.Mode().Perm())
	}
}

func TestInvalidCredentialsStopAutomaticLogin(t *testing.T) {
	loginNeeded := portal.CheckResult{Status: portal.StatusPortalLoginNeeded}
	fake := &fakePortal{
		constant: &loginNeeded,
		loginErr: &portal.Error{Code: portal.CodeInvalidCredentials},
	}
	runner, paths := newTestDaemon(t, fake, nil, "")

	if err := os.MkdirAll(paths.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	envFile := paths.EnvFile
	if err := os.WriteFile(envFile, []byte("GSBWIFI_TC_KIMLIK=a\nGSBWIFI_SIFRE=b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runner.credentialKey = runner.currentCredentialKey()

	var status plugin.Status
	for i := 0; i < 5; i++ {
		status = runner.Once(context.Background())
	}
	if got := fake.loginCall.Load(); got != 1 {
		t.Fatalf("login must be attempted once, got %d", got)
	}
	if status.State != plugin.StateLoginFailed || status.LastError != string(portal.CodeInvalidCredentials) {
		t.Fatalf("unexpected status %+v", status)
	}

	later := time.Now().Add(2 * time.Minute)
	if err := os.Chtimes(envFile, later, later); err != nil {
		t.Fatal(err)
	}
	status = runner.Once(context.Background())
	if got := fake.loginCall.Load(); got != 2 {
		t.Fatalf("login must be retried after .env change, got %d", got)
	}
	if status.LastError != string(portal.CodeInvalidCredentials) {
		t.Fatalf("unexpected status after retry %+v", status)
	}
}

func TestCaptchaStopsAfterThreeAttempts(t *testing.T) {
	loginNeeded := portal.CheckResult{Status: portal.StatusPortalLoginNeeded}
	fake := &fakePortal{
		constant: &loginNeeded,
		loginErr: &portal.Error{Code: portal.CodeCaptchaRequired},
	}
	runner, _ := newTestDaemon(t, fake, nil, "")

	for i := 0; i < 5; i++ {
		runner.Once(context.Background())
	}
	if got := fake.loginCall.Load(); got != captchaStopAfter {
		t.Fatalf("login attempts = %d, want %d", got, captchaStopAfter)
	}
}

func TestOnceSkipStateWriteKeepsDaemonState(t *testing.T) {
	paths := config.NewPathsFor(t.TempDir())
	cfg := config.Defaults()
	cfg.Paths = paths
	cfg.Credentials = config.Credentials{TCKimlik: "test-user", Sifre: "secret"}
	original := plugin.NewStatus("test")
	original.State = plugin.StateLoginFailed
	original.LastError = string(portal.CodeInvalidCredentials)
	original.Running = true
	original.Details.PID = os.Getpid()
	original.LastCheckAt = time.Now().Format(time.RFC3339)
	if err := plugin.WriteStatus(paths.StateDir, original); err != nil {
		t.Fatal(err)
	}

	runner, err := New(Options{Config: cfg, Portal: &fakePortal{}, Version: "test", SkipStateWrite: true})
	if err != nil {
		t.Fatal(err)
	}
	status := runner.Once(context.Background())
	if status.State != plugin.StateConnected {
		t.Fatalf("unexpected in-memory status %+v", status)
	}

	loaded, err := plugin.ReadStatus(paths.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.State != plugin.StateLoginFailed || loaded.LastError != string(portal.CodeInvalidCredentials) {
		t.Fatalf("state file was overwritten: %+v", loaded)
	}
}

func TestNextDelayFastPollWhenDisconnected(t *testing.T) {
	runner, _ := newTestDaemon(t, &fakePortal{}, nil, "")
	runner.cfg.CheckInterval = 60 * time.Second
	if got := runner.nextDelay(plugin.StateConnected); got != 60*time.Second {
		t.Fatalf("connected delay = %v, want 60s", got)
	}
	if got := runner.nextDelay(plugin.StateDisconnected); got != 10*time.Second {
		t.Fatalf("disconnected delay = %v, want 10s", got)
	}
	runner.cfg.CheckInterval = 5 * time.Second
	if got := runner.nextDelay(plugin.StateDisconnected); got != 5*time.Second {
		t.Fatalf("short interval delay = %v, want 5s", got)
	}
}

func TestNextDelayResetsAfterSuccess(t *testing.T) {
	fake := &fakePortal{}
	runner, _ := newTestDaemon(t, fake, nil, "")
	runner.cfg.CheckInterval = 10 * time.Second

	if got := runner.nextDelay(plugin.StateCaptchaRequired); got <= 10*time.Second {
		t.Fatalf("expected backoff, got %v", got)
	}
	if got := runner.nextDelay(plugin.StateConnected); got != 10*time.Second {
		t.Fatalf("expected reset after success, got %v", got)
	}
}

func TestNewLoadsPreviousLoginTimestamp(t *testing.T) {
	paths := config.NewPathsFor(t.TempDir())
	cfg := config.Defaults()
	cfg.Paths = paths
	if err := plugin.WriteStatus(paths.StateDir, plugin.Status{
		SchemaVersion: 1,
		State:         plugin.StateConnected,
		Details:       plugin.Details{LastLoginAt: "2026-12-08T01:40:12+03:00"},
	}); err != nil {
		t.Fatal(err)
	}
	runner, err := New(Options{Config: cfg, Portal: &fakePortal{}, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	status := runner.Once(context.Background())
	if status.Details.LastLoginAt != "2026-12-08T01:40:12+03:00" {
		t.Fatalf("last login not preserved: %s", status.Details.LastLoginAt)
	}
}
