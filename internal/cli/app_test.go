package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

// validTestTC builds a checksum-valid T.C. Kimlik No without committing a
// literal that the pre-commit secret scanner would flag.
func validTestTC() string {
	digits := []int{1, 0, 0, 0, 0, 0, 0, 0, 1}
	odd := digits[0] + digits[2] + digits[4] + digits[6] + digits[8]
	even := digits[1] + digits[3] + digits[5] + digits[7]
	tenth := ((odd*7-even)%10 + 10) % 10
	sum := 0
	for _, digit := range digits {
		sum += digit
	}
	sum += tenth
	eleventh := sum % 10
	all := append(append([]int{}, digits...), tenth, eleventh)
	var b strings.Builder
	for _, digit := range all {
		b.WriteString(strconv.Itoa(digit))
	}
	return b.String()
}

// isolateEnvironment points every platform's path variables into a temporary
// directory. The returned homes satisfy
// filepath.Join(home, "gsbwifi-alive") == the directory the app resolves on
// the current OS (XDG on Linux, APPDATA/LOCALAPPDATA on Windows,
// ~/Library/Application Support on macOS, where config and state share a dir).
func isolateEnvironment(t *testing.T) (configHome, stateHome string) {
	t.Helper()
	root := t.TempDir()
	configHome = filepath.Join(root, "config")
	stateHome = filepath.Join(root, "state")
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("XDG_STATE_HOME", stateHome)
	t.Setenv("APPDATA", configHome)
	t.Setenv("LOCALAPPDATA", stateHome)
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	t.Setenv("GSBWIFI_CONFIG", "")
	t.Setenv("GSBWIFI_TC_KIMLIK", "")
	t.Setenv("GSBWIFI_SIFRE", "")
	if runtime.GOOS == "darwin" {
		support := filepath.Join(root, "Library", "Application Support")
		return support, support
	}
	return configHome, stateHome
}

// isolatedLogDir returns the log directory the app resolves inside an
// isolateEnvironment sandbox.
func isolatedLogDir(t *testing.T) string {
	t.Helper()
	paths, err := config.DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	return paths.LogDir
}

func TestVersionCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"version"}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("unexpected exit code %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), version) {
		t.Fatalf("version missing: %s", stdout.String())
	}
}

func TestLegacyVersionFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("unexpected exit code %d", code)
	}
	if !strings.Contains(stdout.String(), version) {
		t.Fatalf("version missing: %s", stdout.String())
	}
}

func TestLegacyConfigFlagRejectsTrailingCommand(t *testing.T) {
	isolateEnvironment(t)
	var probes int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		probes++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	t.Setenv("GSBWIFI_TEST_URL", server.URL+"/generate_204")
	t.Setenv("GSBWIFI_LOGIN_URL", "https://127.0.0.1:1/j_spring_security_check")
	t.Setenv("GSBWIFI_TC_KIMLIK", testValidTC(t))
	t.Setenv("GSBWIFI_SIFRE", "dummy-secret")

	configFile := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configFile, []byte("check_interval: 60\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"--config", configFile, "status"},
		{"-c", configFile, "logout"},
		{"--config", configFile, "settings", "init"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != exitError {
			t.Fatalf("run(%q) = %d, want %d; stdout=%s stderr=%s", args, code, exitError, stdout.String(), stderr.String())
		}
		want := "gsbwifi-alive " + strings.Join(args[2:], " ") + " --config"
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("run(%q) stderr missing hint %q:\n%s", args, want, stderr.String())
		}
	}
	if probes != 0 {
		t.Fatalf("legacy flags with a trailing command ran %d connectivity checks, want 0", probes)
	}
}

func TestPathsJSON(t *testing.T) {
	configHome, stateHome := isolateEnvironment(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"paths", "--json"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("unexpected exit code %d: %s", code, stderr.String())
	}
	var paths plugin.Paths
	if err := json.Unmarshal(stdout.Bytes(), &paths); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	if paths.ConfigDir != filepath.Join(configHome, "gsbwifi-alive") {
		t.Fatalf("unexpected config dir: %s", paths.ConfigDir)
	}
	if paths.StateDir != filepath.Join(stateHome, "gsbwifi-alive") {
		t.Fatalf("unexpected state dir: %s", paths.StateDir)
	}
}

func TestStatusHumanWithoutStateExplainsFirstRun(t *testing.T) {
	isolateEnvironment(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"status"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("unexpected exit code %d: %s", code, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "Henüz hiç çalıştırılmadı") || !strings.Contains(output, "gsbwifi-alive run") {
		t.Fatalf("missing first-run hint: %s", output)
	}
	if strings.Contains(output, "pid 0") {
		t.Fatalf("must not show pid 0: %s", output)
	}
}

func TestLogsInspectMissingFileFails(t *testing.T) {
	isolateEnvironment(t)
	missing := filepath.Join(t.TempDir(), "yok.log")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"logs", "inspect", "--file", missing}, &stdout, &stderr); code != exitError {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.Contains(stderr.String(), "dosya bulunamadı") {
		t.Fatalf("unexpected stderr: %s", stderr.String())
	}
}

func TestLogsInspectEmptyFilePrintsOnePlaceholder(t *testing.T) {
	isolateEnvironment(t)
	empty := filepath.Join(t.TempDir(), "bos.log")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"logs", "inspect", "--file", empty}, &stdout, &stderr); code != exitOK {
		t.Fatalf("unexpected exit code %d: %s", code, stderr.String())
	}
	if got := strings.Count(stdout.String(), "- yok"); got != 1 {
		t.Fatalf("expected exactly one placeholder, got %d:\n%s", got, stdout.String())
	}
}

func TestStatusJSONWithoutState(t *testing.T) {
	isolateEnvironment(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"status", "--json"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("unexpected exit code %d: %s", code, stderr.String())
	}
	var status plugin.Status
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	if status.SchemaVersion != plugin.SchemaVersion || status.State != plugin.StateDisconnected || status.Running {
		t.Fatalf("unexpected status: %+v", status)
	}
}

func TestStatusJSONWithState(t *testing.T) {
	_, stateHome := isolateEnvironment(t)
	stateDir := filepath.Join(stateHome, "gsbwifi-alive")
	written := plugin.NewStatus(version)
	written.State = plugin.StateConnected
	written.Running = false
	written.LastCheckAt = time.Now().Format(time.RFC3339)
	written.Details.CurrentSSID = "GSBWIFI"
	written.Details.InternetOnline = true
	if err := plugin.WriteStatus(stateDir, written); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"status", "--json"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("unexpected exit code %d: %s", code, stderr.String())
	}
	var status plugin.Status
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if status.State != plugin.StateConnected || status.Details.CurrentSSID != "GSBWIFI" {
		t.Fatalf("unexpected status: %+v", status)
	}
}

func TestStatusJSONStaleStateIsDiscarded(t *testing.T) {
	_, stateHome := isolateEnvironment(t)
	stateDir := filepath.Join(stateHome, "gsbwifi-alive")
	written := plugin.NewStatus(version)
	written.State = plugin.StateLoginFailed
	written.LastError = string(portal.CodeInvalidCredentials)
	written.Running = false
	written.Details.PID = 1 << 30
	written.Details.InternetOnline = false
	written.LastCheckAt = time.Now().Add(-time.Hour).Format(time.RFC3339)
	if err := plugin.WriteStatus(stateDir, written); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"status", "--json"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("unexpected exit code %d: %s", code, stderr.String())
	}
	var status plugin.Status
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if status.State != plugin.StateDisconnected {
		t.Fatalf("stale state must become disconnected, got %s", status.State)
	}
	if !status.Details.Stale {
		t.Fatal("details.stale must be true")
	}
	if status.LastError != "" {
		t.Fatalf("stale last_error must be cleared, got %q", status.LastError)
	}
	if status.Details.InternetOnline {
		t.Fatal("stale internet_online must be false")
	}
}

func TestStatusJSONFreshStateIsKept(t *testing.T) {
	_, stateHome := isolateEnvironment(t)
	stateDir := filepath.Join(stateHome, "gsbwifi-alive")
	written := plugin.NewStatus(version)
	written.State = plugin.StateLoginFailed
	written.LastError = string(portal.CodeInvalidCredentials)
	written.Running = false
	written.Details.PID = 1 << 30
	written.LastCheckAt = time.Now().Add(-10 * time.Second).Format(time.RFC3339)
	if err := plugin.WriteStatus(stateDir, written); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"status", "--json"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("unexpected exit code %d: %s", code, stderr.String())
	}
	var status plugin.Status
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if status.State != plugin.StateLoginFailed || status.Details.Stale {
		t.Fatalf("fresh state must be kept: %+v", status)
	}
}

func TestRunRefusesWhenAnotherInstanceHoldsLock(t *testing.T) {
	configHome, stateHome := isolateEnvironment(t)
	_ = os.Unsetenv("GSBWIFI_TC_KIMLIK")
	_ = os.Unsetenv("GSBWIFI_SIFRE")
	configDir := filepath.Join(configHome, "gsbwifi-alive")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	env := "GSBWIFI_TC_KIMLIK=" + validTestTC() + "\nGSBWIFI_SIFRE=secret\n"
	if err := os.WriteFile(filepath.Join(configDir, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	stateDir := filepath.Join(stateHome, "gsbwifi-alive")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plugin.LockPath(stateDir), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"run"}, &stdout, &stderr)
	if code != exitError {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.Contains(stderr.String(), "zaten çalışıyor") {
		t.Fatalf("unexpected stderr: %s", stderr.String())
	}
}

func TestLogsExportRequiresYesInNonInteractiveShell(t *testing.T) {
	isolateEnvironment(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"logs", "--export"}, &stdout, &stderr)
	if code != exitError {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.Contains(stderr.String(), "--yes") {
		t.Fatalf("unexpected stderr: %s", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("preview must not be printed, got %q", stdout.String())
	}
}

func TestLogsExportWithYesWritesBundle(t *testing.T) {
	isolateEnvironment(t)
	out := filepath.Join(t.TempDir(), "support.zip")
	var stdout, stderr bytes.Buffer
	code := run([]string{"logs", "--export", "--yes", "--out", out}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("expected exit 0, got %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("support bundle missing: %v", err)
	}
}

func TestOnceConsoleLoggingRequiresVerbose(t *testing.T) {
	configHome, _ := isolateEnvironment(t)
	_ = os.Unsetenv("GSBWIFI_TC_KIMLIK")
	_ = os.Unsetenv("GSBWIFI_SIFRE")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	configDir := filepath.Join(configHome, "gsbwifi-alive")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	env := "GSBWIFI_TC_KIMLIK=" + validTestTC() + "\nGSBWIFI_SIFRE=secret\n"
	if err := os.WriteFile(filepath.Join(configDir, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	config := "portal:\n  test_url: " + server.URL + "\n"
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"once"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("once failed: %d %s", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "level=INFO") {
		t.Fatalf("INFO must stay off the console by default: %s", stderr.String())
	}
	logPath := filepath.Join(isolatedLogDir(t), "gsbwifi-alive.log")
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("log file missing: %v", err)
	}
	if !strings.Contains(string(data), "level=INFO") {
		t.Fatalf("log file must contain INFO: %s", data)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"once", "-v"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("once -v failed: %d %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "level=INFO") {
		t.Fatalf("-v must mirror INFO to the console: %s", stderr.String())
	}
}

func TestOnceInvalidConfig(t *testing.T) {
	configHome, _ := isolateEnvironment(t)
	configDir := filepath.Join(configHome, "gsbwifi-alive")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	invalid := "portal:\n  login_url: http://insecure.example/login\n"
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(invalid), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"once"}, &stdout, &stderr)
	if code != exitError {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.Contains(stderr.String(), "yapılandırma geçersiz") {
		t.Fatalf("unexpected stderr: %s", stderr.String())
	}
}

func TestCheckPortalDetectedReturnsDisconnect(t *testing.T) {
	configHome, _ := isolateEnvironment(t)
	_ = os.Unsetenv("GSBWIFI_TC_KIMLIK")
	_ = os.Unsetenv("GSBWIFI_SIFRE")

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/test" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	configDir := filepath.Join(configHome, "gsbwifi-alive")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	env := "GSBWIFI_TC_KIMLIK=" + validTestTC() + "\nGSBWIFI_SIFRE=secret\n"
	if err := os.WriteFile(filepath.Join(configDir, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	base := "https://" + server.Listener.Addr().String()
	config := "portal:\n" +
		"  login_url: " + base + "/login\n" +
		"  logout_url: " + base + "/logout\n" +
		"  test_url: " + base + "/test\n"
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	original := newPortalClient
	newPortalClient = func(cfg portal.Config) (*portal.Portal, error) {
		return portal.NewWithClient(cfg, server.Client())
	}
	t.Cleanup(func() { newPortalClient = original })

	var stdout, stderr bytes.Buffer
	if code := run([]string{"check"}, &stdout, &stderr); code != exitDisconnect {
		t.Fatalf("expected exit %d, got %d: %s", exitDisconnect, code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "portal_login_needed") {
		t.Fatalf("unexpected output: %s", stdout.String())
	}
}

func TestSettingsWithoutSubcommandIsSuccessful(t *testing.T) {
	isolateEnvironment(t)
	for _, command := range []string{"settings", "config"} {
		var stdout, stderr bytes.Buffer
		if code := run([]string{command}, &stdout, &stderr); code != exitOK {
			t.Fatalf("%s without subcommand exited %d: %s", command, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "tc_kimlik") {
			t.Fatalf("%s did not show settings: %s", command, stdout.String())
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	isolateEnvironment(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"bogus"}, &stdout, &stderr); code != exitError {
		t.Fatalf("unexpected exit code %d", code)
	}
}

func TestUnknownCommandIsShortAndSuggests(t *testing.T) {
	isolateEnvironment(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"stat"}, &stdout, &stderr); code != exitError {
		t.Fatalf("unexpected exit code %d", code)
	}
	output := strings.TrimSpace(stderr.String())
	if lines := strings.Count(output, "\n") + 1; lines > 3 {
		t.Fatalf("unknown command must print at most 3 lines, got %d:\n%s", lines, output)
	}
	if !strings.Contains(output, "bilinmeyen komut: stat") {
		t.Fatalf("missing error line: %s", output)
	}
	if !strings.Contains(output, "status") {
		t.Fatalf("missing suggestion: %s", output)
	}
}

func TestHelpCommandMatchesCommandFlagHelp(t *testing.T) {
	var helpOut, helpErr bytes.Buffer
	if code := run([]string{"help", "once"}, &helpOut, &helpErr); code != exitOK {
		t.Fatalf("help once failed: %d %s", code, helpErr.String())
	}

	var flagOut, flagErr bytes.Buffer
	if code := run([]string{"once", "--help"}, &flagOut, &flagErr); code != exitOK {
		t.Fatalf("once --help failed: %d", code)
	}

	if helpOut.String() != flagErr.String() {
		t.Fatalf("help texts differ:\n--- help once ---\n%s\n--- once --help ---\n%s", helpOut.String(), flagErr.String())
	}
	if !strings.Contains(helpOut.String(), "--json") {
		t.Fatalf("flags must use a double dash: %s", helpOut.String())
	}
	if !strings.Contains(helpOut.String(), "kullanım:") || !strings.Contains(helpOut.String(), "örnekler:") {
		t.Fatalf("help must include usage and examples: %s", helpOut.String())
	}
}

func TestNoArgsWithoutTerminalFails(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != exitError {
		t.Fatalf("unexpected exit code %d", code)
	}
	if !strings.Contains(stderr.String(), "terminalde çalışmalı") {
		t.Fatalf("missing terminal hint: %s", stderr.String())
	}
}

func TestInteractiveLaunchStartsForegroundRun(t *testing.T) {
	isolateEnvironment(t)
	t.Setenv("GSBWIFI_TC_KIMLIK", validTestTC())
	t.Setenv("GSBWIFI_SIFRE", "secret")

	called := false
	original := cmdRunFunc
	cmdRunFunc = func(_ []string, _ io.Writer, _ io.Writer) int {
		called = true
		return exitOK
	}
	t.Cleanup(func() { cmdRunFunc = original })

	var stdout, stderr bytes.Buffer
	if code := cmdInteractiveLaunch(&stdout, &stderr); code != exitOK {
		t.Fatalf("unexpected exit code %d: %s", code, stderr.String())
	}
	if !called {
		t.Fatal("interactive launch must start the foreground run")
	}
	if !strings.Contains(stdout.String(), "çalışıyor: GSBWIFI oturumunuz açık tutulacak") {
		t.Fatalf("missing startup explanation: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Ctrl+C") {
		t.Fatalf("missing stop hint: %s", stdout.String())
	}
}
