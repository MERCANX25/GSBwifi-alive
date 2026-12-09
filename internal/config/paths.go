// Package config resolves platform-standard paths and loads gsbwifi-alive
// configuration from environment variables, config_dir/.env and config.yaml.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Paths holds the platform-standard directories used by gsbwifi-alive.
//
// The .env file is intentionally bound to ConfigDir only: reading it from the
// current working directory is forbidden so that a repository checkout can
// never leak credentials into a commit.
type Paths struct {
	ConfigDir  string
	LogDir     string
	StateDir   string
	ConfigFile string
	EnvFile    string
}

// DefaultPaths resolves the paths for the current OS.
func DefaultPaths() (Paths, error) {
	return resolvePaths(runtime.GOOS, os.Getenv, os.UserHomeDir)
}

func resolvePaths(goos string, getenv func(string) string, userHome func() (string, error)) (Paths, error) {
	switch goos {
	case "windows":
		appData := getenv("APPDATA")
		if appData == "" {
			return Paths{}, fmt.Errorf("APPDATA ortam değişkeni tanımlı değil; Windows oturumunu normal kullanıcı olarak açın veya GSBWIFI_CONFIG ile bir config yolu verin")
		}
		localAppData := getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = appData
		}
		configDir := filepath.Join(appData, "gsbwifi-alive")
		stateDir := filepath.Join(localAppData, "gsbwifi-alive")
		return buildPaths(configDir, stateDir, filepath.Join(stateDir, "logs")), nil
	case "darwin":
		home, err := userHome()
		if err != nil {
			return Paths{}, fmt.Errorf("resolve home directory: %w", err)
		}
		configDir := filepath.Join(home, "Library", "Application Support", "gsbwifi-alive")
		return buildPaths(configDir, configDir, filepath.Join(home, "Library", "Logs", "gsbwifi-alive")), nil
	default:
		home, err := userHome()
		if err != nil {
			return Paths{}, fmt.Errorf("resolve home directory: %w", err)
		}
		configHome := getenv("XDG_CONFIG_HOME")
		if configHome == "" {
			configHome = filepath.Join(home, ".config")
		}
		stateHome := getenv("XDG_STATE_HOME")
		if stateHome == "" {
			stateHome = filepath.Join(home, ".local", "state")
		}
		configDir := filepath.Join(configHome, "gsbwifi-alive")
		stateDir := filepath.Join(stateHome, "gsbwifi-alive")
		return buildPaths(configDir, stateDir, filepath.Join(stateDir, "logs")), nil
	}
}

func buildPaths(configDir, stateDir, logDir string) Paths {
	return Paths{
		ConfigDir:  configDir,
		LogDir:     logDir,
		StateDir:   stateDir,
		ConfigFile: filepath.Join(configDir, "config.yaml"),
		EnvFile:    filepath.Join(configDir, ".env"),
	}
}

// WithConfigFile returns a copy of p that uses path as the configuration file
// and treats that file's directory as the configuration directory.
func (p Paths) WithConfigFile(path string) Paths {
	absolute, err := filepath.Abs(path)
	if err == nil {
		path = absolute
	}
	dir := filepath.Dir(path)
	p.ConfigDir = dir
	p.ConfigFile = path
	p.EnvFile = filepath.Join(dir, ".env")
	return p
}

// ResolvePaths returns default paths, optionally overridden by configFile.
func ResolvePaths(configFile string) (Paths, error) {
	paths, err := DefaultPaths()
	if err != nil {
		return Paths{}, err
	}
	if configFile != "" {
		paths = paths.WithConfigFile(configFile)
	}
	return paths, nil
}
