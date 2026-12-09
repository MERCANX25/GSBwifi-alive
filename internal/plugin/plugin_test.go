package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func TestPathsJSONSchema(t *testing.T) {
	value := Paths{
		ConfigDir:  "/c",
		LogDir:     "/l",
		StateDir:   "/s",
		ConfigFile: "/c/config.yaml",
		EnvFile:    "/c/.env",
	}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"config_dir", "log_dir", "state_dir", "config_file", "env_file"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing key %s in %s", key, data)
		}
	}
}

func TestStatusJSONSchema(t *testing.T) {
	status := NewStatus("test-version")
	status.Running = true
	status.State = StateConnected
	status.LastCheckAt = "2026-12-08T02:15:00+03:00"
	status.Details.CurrentSSID = "GSBWIFI"
	status.Details.InternetOnline = true

	data, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"schema_version", "version", "running", "state", "last_check_at", "last_error", "details"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing key %s in %s", key, data)
		}
	}
	details, ok := decoded["details"].(map[string]any)
	if !ok {
		t.Fatalf("details is not an object: %s", data)
	}
	for _, key := range []string{"os", "arch", "pid", "current_ssid", "target_ssid", "on_target_network", "internet_online", "last_login_at"} {
		if _, ok := details[key]; !ok {
			t.Fatalf("missing details.%s in %s", key, data)
		}
	}
	if decoded["schema_version"].(float64) != 1 {
		t.Fatalf("unexpected schema version: %v", decoded["schema_version"])
	}
}

func TestWriteReadStatusRoundTrip(t *testing.T) {
	dir := t.TempDir()
	status := NewStatus("test-version")
	status.Running = true
	status.State = StateLoginInProgress
	status.LastError = "timeout"
	status.Details.TargetSSID = "GSBWIFI"

	if err := WriteStatus(dir, status); err != nil {
		t.Fatal(err)
	}
	loaded, err := ReadStatus(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.State != StateLoginInProgress || loaded.LastError != "timeout" || loaded.Details.TargetSSID != "GSBWIFI" {
		t.Fatalf("unexpected round trip: %+v", loaded)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(StatusPath(dir))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("status file must be 0600, got %04o", info.Mode().Perm())
		}
	}
}

func TestReadStatusMissing(t *testing.T) {
	if _, err := ReadStatus(t.TempDir()); !errors.Is(err, ErrNoState) {
		t.Fatalf("expected ErrNoState, got %v", err)
	}
}

func TestRunLockRejectsSecondHolder(t *testing.T) {
	dir := t.TempDir()
	first, err := AcquireLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()
	_, err = AcquireLock(dir)
	var busy *AlreadyRunningError
	if !errors.As(err, &busy) {
		t.Fatalf("expected AlreadyRunningError, got %v", err)
	}
	if busy.PID != os.Getpid() {
		t.Fatalf("unexpected pid %d", busy.PID)
	}
	if pid, held := LockHeld(dir); !held || pid != os.Getpid() {
		t.Fatalf("LockHeld = %d,%t; want own pid,true", pid, held)
	}
}

// Issue #5: a leftover run.lock whose PID belongs to a live, unrelated
// process (PID reuse after a crash) must not block a new run.
func TestRunLockIgnoresLeftoverFileWithLivePID(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(LockPath(dir), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, held := LockHeld(dir); held {
		t.Fatal("unlocked leftover file must not count as held")
	}
	lock, err := AcquireLock(dir)
	if err != nil {
		t.Fatalf("leftover lock file blocked acquisition: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestRunLockTakesOverStaleLock(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(LockPath(dir), []byte("1073741824\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock, err := AcquireLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	pid, held := LockHeld(dir)
	if !held || pid != os.Getpid() {
		t.Fatalf("new lock not held by this process: pid=%d held=%t", pid, held)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(LockPath(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock file must be removed, stat err = %v", err)
	}
	if _, held := LockHeld(filepath.Dir(LockPath(dir))); held {
		t.Fatal("released lock must not be held")
	}
}

func TestStale(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	status := NewStatus("test")
	status.Running = false
	status.Details.PID = 1 << 30

	status.LastCheckAt = ""
	if !status.Stale(now, time.Minute) {
		t.Fatal("empty last_check_at must be stale")
	}

	status.LastCheckAt = now.Add(-time.Hour).Format(time.RFC3339)
	if !status.Stale(now, time.Minute) {
		t.Fatal("one hour old snapshot must be stale")
	}

	status.LastCheckAt = now.Add(-10 * time.Second).Format(time.RFC3339)
	if status.Stale(now, time.Minute) {
		t.Fatal("ten second old snapshot must be fresh")
	}

	status.Running = true
	status.Details.PID = os.Getpid()
	status.LastCheckAt = ""
	if status.Stale(now, time.Minute) {
		t.Fatal("a live process is never stale")
	}
}

func TestEffectiveRunning(t *testing.T) {
	status := NewStatus("test-version")
	status.Running = true
	status.Details.PID = os.Getpid()
	if !status.EffectiveRunning() {
		t.Fatal("current process must be alive")
	}

	status.Running = false
	if status.EffectiveRunning() {
		t.Fatal("running=false must win")
	}

	status.Running = true
	status.Details.PID = 1 << 30
	if status.EffectiveRunning() {
		t.Fatal("bogus pid must not be alive")
	}
}
