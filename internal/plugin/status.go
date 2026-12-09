package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// SchemaVersion is the plugin contract version.
const SchemaVersion = 1

// StateFileName is the runtime status file inside StateDir.
const StateFileName = "state.json"

// Canonical state values (lowercase).
const (
	StateConnected         = "connected"
	StatePortalLoginNeeded = "portal_login_needed"
	StateLoginInProgress   = "login_in_progress"
	StateCaptchaRequired   = "captcha_required"
	StateLoginFailed       = "login_failed"
	StateDisconnected      = "disconnected"
)

// Status is the `status --json` schema. It is identical for the NerveDispatch
// UI card and wifiSentinel's portal_helper_status_cmd integration.
type Status struct {
	SchemaVersion int     `json:"schema_version"`
	Version       string  `json:"version"`
	Running       bool    `json:"running"`
	State         string  `json:"state"`
	LastCheckAt   string  `json:"last_check_at"`
	LastError     string  `json:"last_error"`
	Details       Details `json:"details"`
}

// Details carries diagnostics that are safe to publish.
type Details struct {
	OS              string `json:"os"`
	Arch            string `json:"arch"`
	PID             int    `json:"pid"`
	CurrentSSID     string `json:"current_ssid"`
	TargetSSID      string `json:"target_ssid"`
	OnTargetNetwork bool   `json:"on_target_network"`
	InternetOnline  bool   `json:"internet_online"`
	LastLoginAt     string `json:"last_login_at"`
	// Stale marks a snapshot that is too old to describe the current state.
	Stale bool `json:"stale"`
}

// ErrNoState means the daemon has not written a state file yet.
var ErrNoState = errors.New("no daemon state")

// NewStatus returns an empty but valid status document.
func NewStatus(version string) Status {
	return Status{
		SchemaVersion: SchemaVersion,
		Version:       version,
		State:         StateDisconnected,
		Details: Details{
			OS:   runtime.GOOS,
			Arch: runtime.GOARCH,
			PID:  os.Getpid(),
		},
	}
}

// StatusPath returns the status file path for stateDir.
func StatusPath(stateDir string) string {
	return filepath.Join(stateDir, StateFileName)
}

// ReadStatus loads the persisted status.
func ReadStatus(stateDir string) (Status, error) {
	data, err := os.ReadFile(StatusPath(stateDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Status{}, ErrNoState
		}
		return Status{}, fmt.Errorf("read status: %w", err)
	}
	var status Status
	if err := json.Unmarshal(data, &status); err != nil {
		return Status{}, fmt.Errorf("parse status: %w", err)
	}
	return status, nil
}

// WriteStatus atomically writes status with owner-only permissions.
func WriteStatus(stateDir string, status Status) error {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return fmt.Errorf("encode status: %w", err)
	}
	data = append(data, '\n')

	temp, err := os.CreateTemp(stateDir, ".state-*.json")
	if err != nil {
		return fmt.Errorf("create temporary status file: %w", err)
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempName)
		}
	}()

	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("write status: %w", err)
	}
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return fmt.Errorf("chmod status: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("sync status: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close status: %w", err)
	}

	target := StatusPath(stateDir)
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replace status file: %w", err)
	}
	if err := os.Rename(tempName, target); err != nil {
		return fmt.Errorf("rename status file: %w", err)
	}
	cleanup = false
	return nil
}

// EffectiveRunning reports whether the persisted status belongs to a live
// process.
func (s Status) EffectiveRunning() bool {
	if !s.Running || s.Details.PID <= 0 {
		return false
	}
	return ProcessAlive(s.Details.PID)
}

// StaleTolerance is the minimum age after which a snapshot from a dead process
// is considered stale. wifiSentinel's portal_grace_sec defaults to 75s, so the
// minimum keeps fresh data useful while older data is discarded.
const StaleTolerance = 180 * time.Second

// Stale reports whether the snapshot is too old to describe the current state.
// A snapshot stays fresh while its process is alive, or while last_check_at is
// younger than max(3*interval, StaleTolerance).
func (s Status) Stale(now time.Time, interval time.Duration) bool {
	if s.EffectiveRunning() {
		return false
	}
	lastCheck := strings.TrimSpace(s.LastCheckAt)
	if lastCheck == "" {
		return true
	}
	checkedAt, err := time.Parse(time.RFC3339, lastCheck)
	if err != nil {
		return true
	}
	threshold := 3 * interval
	if threshold < StaleTolerance {
		threshold = StaleTolerance
	}
	return now.Sub(checkedAt) > threshold
}
