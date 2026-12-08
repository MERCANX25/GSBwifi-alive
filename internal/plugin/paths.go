// Package plugin defines the machine-readable contracts shared with
// NerveDispatch and wifiSentinel: `paths --json` and `status --json`.
package plugin

import "github.com/Mefamex/GSBwifi-alive/internal/config"

// Paths is the `paths --json` schema.
type Paths struct {
	ConfigDir  string `json:"config_dir"`
	LogDir     string `json:"log_dir"`
	StateDir   string `json:"state_dir"`
	ConfigFile string `json:"config_file"`
	EnvFile    string `json:"env_file"`
}

// FromConfig converts resolved configuration paths to the public schema.
func FromConfig(paths config.Paths) Paths {
	return Paths{
		ConfigDir:  paths.ConfigDir,
		LogDir:     paths.LogDir,
		StateDir:   paths.StateDir,
		ConfigFile: paths.ConfigFile,
		EnvFile:    paths.EnvFile,
	}
}
