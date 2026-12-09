package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

func isolateEnvironment(t *testing.T) (configHome, stateHome string) {
	t.Helper()
	root := t.TempDir()
	configHome = filepath.Join(root, "config")
	stateHome = filepath.Join(root, "state")
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("XDG_STATE_HOME", stateHome)
	t.Setenv("HOME", root)
	t.Setenv("GSBWIFI_CONFIG", "")
	t.Setenv("GSBWIFI_TC_KIMLIK", "")
	t.Setenv("GSBWIFI_SIFRE", "")
	return configHome, stateHome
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
	if !strings.Contains(stderr.String(), "invalid configuration") {
		t.Fatalf("unexpected stderr: %s", stderr.String())
	}
}

func TestUnknownCommand(t *testing.T) {
	isolateEnvironment(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"bogus"}, &stdout, &stderr); code != exitError {
		t.Fatalf("unexpected exit code %d", code)
	}
}

func TestNoArgsPrintsUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != exitOK {
		t.Fatalf("unexpected exit code %d", code)
	}
	if !strings.Contains(stdout.String(), "Kullanım") {
		t.Fatalf("usage missing: %s", stdout.String())
	}
}
