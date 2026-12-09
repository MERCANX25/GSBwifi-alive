package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/logx"
	"gopkg.in/yaml.v3"
)

const (
	// DefaultLoginURL is the GSBWIFI captive portal login endpoint.
	DefaultLoginURL = "https://wifi.gsb.gov.tr/j_spring_security_check"
	// DefaultLogoutURL is the GSBWIFI captive portal logout endpoint.
	DefaultLogoutURL = "https://wifi.gsb.gov.tr/logout"
	// DefaultTestURL is a captive-portal detection endpoint that answers 204
	// when the network is online.
	DefaultTestURL = "http://connectivitycheck.gstatic.com/generate_204"

	DefaultUsernameField = "j_username"
	DefaultPasswordField = "j_password"
	DefaultSuccessText   = "giriş başarılı"

	DefaultCheckInterval = 60 * time.Second
	MinCheckInterval     = 5 * time.Second
)

// Credentials holds the portal login credentials. Values are never logged:
// callers must wrap them in logx.Secret before logging.
type Credentials struct {
	TCKimlik string
	Sifre    string
}

// Portal holds captive-portal endpoints and form details.
type Portal struct {
	LoginURL      string
	LogoutURL     string
	TestURL       string
	UsernameField string
	PasswordField string
	SuccessText   string
}

// Config is the fully resolved runtime configuration.
type Config struct {
	Credentials   Credentials
	TargetSSID    string
	CheckInterval time.Duration
	LogLevel      string
	Portal        Portal
	Paths         Paths
}

// LoadOptions controls configuration loading.
type LoadOptions struct {
	// ConfigFile optionally overrides the config.yaml path.
	ConfigFile string
	// Paths optionally overrides platform path resolution (used by tests).
	Paths *Paths
	// Environ optionally overrides the process environment (used by tests).
	// A nil slice means os.Environ(); an empty non-nil slice means no
	// environment variables.
	Environ []string
}

type fileConfig struct {
	TargetSSID    string      `yaml:"target_ssid"`
	CheckInterval int         `yaml:"check_interval"`
	LogLevel      string      `yaml:"log_level"`
	LoginURL      string      `yaml:"login_url"`
	LogoutURL     string      `yaml:"logout_url"`
	TestURL       string      `yaml:"test_url"`
	UsernameField string      `yaml:"username_field"`
	PasswordField string      `yaml:"password_field"`
	SuccessText   string      `yaml:"success_text"`
	Portal        *filePortal `yaml:"portal"`
}

type filePortal struct {
	LoginURL      string `yaml:"login_url"`
	LogoutURL     string `yaml:"logout_url"`
	TestURL       string `yaml:"test_url"`
	UsernameField string `yaml:"username_field"`
	PasswordField string `yaml:"password_field"`
	SuccessText   string `yaml:"success_text"`
}

// Defaults returns a configuration populated with production defaults.
func Defaults() *Config {
	return &Config{
		CheckInterval: DefaultCheckInterval,
		LogLevel:      "info",
		Portal: Portal{
			LoginURL:      DefaultLoginURL,
			LogoutURL:     DefaultLogoutURL,
			TestURL:       DefaultTestURL,
			UsernameField: DefaultUsernameField,
			PasswordField: DefaultPasswordField,
			SuccessText:   DefaultSuccessText,
		},
	}
}

// Load resolves paths and loads configuration using the documented priority:
// process environment > config_dir/.env > config.yaml > defaults.
func Load(opts LoadOptions) (*Config, error) {
	environ := opts.Environ
	if environ == nil {
		environ = os.Environ()
	}
	envMap := environMap(environ)

	var paths Paths
	var err error
	if opts.Paths != nil {
		paths = *opts.Paths
		if opts.ConfigFile != "" {
			paths = paths.WithConfigFile(opts.ConfigFile)
		}
	} else {
		configFile := opts.ConfigFile
		if configFile == "" {
			configFile = envMap["GSBWIFI_CONFIG"]
		}
		paths, err = ResolvePaths(configFile)
		if err != nil {
			return nil, err
		}
	}

	cfg := Defaults()
	cfg.Paths = paths

	explicitConfig := opts.ConfigFile != "" || (opts.Paths == nil && envMap["GSBWIFI_CONFIG"] != "")

	if err := applyConfigFile(cfg, paths.ConfigFile, explicitConfig); err != nil {
		return nil, err
	}

	dotEnv, err := readDotEnv(paths.EnvFile)
	if err != nil {
		return nil, err
	}
	for key, value := range dotEnv {
		if err := applyKey(cfg, key, value); err != nil {
			return nil, fmt.Errorf("%s: %w", paths.EnvFile, err)
		}
	}
	// Process environment has the highest priority.
	for key, value := range envMap {
		if err := applyKey(cfg, key, value); err != nil {
			return nil, err
		}
	}

	return cfg, nil
}

func applyConfigFile(cfg *Config, path string, required bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !required {
			return nil
		}
		return fmt.Errorf("read config file %s: %w", path, err)
	}

	var fc fileConfig
	if err := yaml.Unmarshal(data, &fc); err != nil {
		return fmt.Errorf("parse config file %s: %w", path, err)
	}

	if fc.TargetSSID != "" {
		cfg.TargetSSID = fc.TargetSSID
	}
	if fc.CheckInterval != 0 {
		cfg.CheckInterval = time.Duration(fc.CheckInterval) * time.Second
	}
	if strings.TrimSpace(fc.LogLevel) != "" {
		cfg.LogLevel = strings.TrimSpace(fc.LogLevel)
	}
	applyPortalFile(cfg, filePortal{
		LoginURL:      fc.LoginURL,
		LogoutURL:     fc.LogoutURL,
		TestURL:       fc.TestURL,
		UsernameField: fc.UsernameField,
		PasswordField: fc.PasswordField,
		SuccessText:   fc.SuccessText,
	})
	if fc.Portal != nil {
		applyPortalFile(cfg, *fc.Portal)
	}
	return nil
}

func applyPortalFile(cfg *Config, fp filePortal) {
	if fp.LoginURL != "" {
		cfg.Portal.LoginURL = fp.LoginURL
	}
	if fp.LogoutURL != "" {
		cfg.Portal.LogoutURL = fp.LogoutURL
	}
	if fp.TestURL != "" {
		cfg.Portal.TestURL = fp.TestURL
	}
	if fp.UsernameField != "" {
		cfg.Portal.UsernameField = fp.UsernameField
	}
	if fp.PasswordField != "" {
		cfg.Portal.PasswordField = fp.PasswordField
	}
	if fp.SuccessText != "" {
		cfg.Portal.SuccessText = fp.SuccessText
	}
}

// EnsureDirs creates the configuration, state and log directories with
// owner-only permissions.
func (c *Config) EnsureDirs() error {
	for _, dir := range []string{c.Paths.ConfigDir, c.Paths.StateDir, c.Paths.LogDir} {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
		}
	}
	return nil
}

// Secrets returns the literal secret values that must never reach logs or
// support bundles.
func (c *Config) Secrets() []string {
	var secrets []string
	if c.Credentials.TCKimlik != "" {
		secrets = append(secrets, c.Credentials.TCKimlik)
	}
	if c.Credentials.Sifre != "" {
		secrets = append(secrets, c.Credentials.Sifre)
	}
	return secrets
}

// Warnings returns non-fatal configuration warnings, such as secrets readable
// by other local users.
func (c *Config) Warnings() []string {
	return filePermissionWarnings(c.Paths.EnvFile, c.Paths.ConfigFile)
}

// Validate checks the configuration invariants required for network access.
func (c *Config) Validate() error {
	var problems []string

	if !logx.ValidTC(c.Credentials.TCKimlik) {
		if isPlaceholder(c.Credentials.TCKimlik) {
			problems = append(problems, "GSBWIFI_TC_KIMLIK ayarlı değil. Ayarlamak için: gsbwifi-alive settings set")
		} else {
			problems = append(problems, "GSBWIFI_TC_KIMLIK 11 haneli geçerli bir T.C. Kimlik No olmalı. Düzeltmek için: gsbwifi-alive settings set")
		}
	}
	if isPlaceholder(c.Credentials.Sifre) {
		problems = append(problems, "GSBWIFI_SIFRE ayarlı değil. Ayarlamak için: gsbwifi-alive settings set")
	}
	if c.CheckInterval < MinCheckInterval {
		problems = append(problems, fmt.Sprintf("check_interval en az %d saniye olmalı. Düzeltmek için: gsbwifi-alive settings init", int(MinCheckInterval/time.Second)))
	}
	if err := validateURL("portal.login_url", c.Portal.LoginURL, true); err != nil {
		problems = append(problems, err.Error())
	}
	if err := validateURL("portal.logout_url", c.Portal.LogoutURL, false); err != nil {
		problems = append(problems, err.Error())
	}
	if err := validateURL("portal.test_url", c.Portal.TestURL, false); err != nil {
		problems = append(problems, err.Error())
	}
	if strings.TrimSpace(c.Portal.UsernameField) == "" {
		problems = append(problems, "portal.username_field boş olmamalı. Düzeltmek için: gsbwifi-alive settings init")
	}
	if strings.TrimSpace(c.Portal.PasswordField) == "" {
		problems = append(problems, "portal.password_field boş olmamalı. Düzeltmek için: gsbwifi-alive settings init")
	}
	if strings.TrimSpace(c.Portal.SuccessText) == "" {
		problems = append(problems, "portal.success_text boş olmamalı. Düzeltmek için: gsbwifi-alive settings init")
	}
	switch strings.ToLower(strings.TrimSpace(c.LogLevel)) {
	case "", "debug", "info", "warn", "warning", "error":
		// ok
	default:
		problems = append(problems, fmt.Sprintf("log_level debug, info, warn veya error olmalı (gelen: %q). Düzeltmek için: gsbwifi-alive settings init", c.LogLevel))
	}

	if len(problems) > 0 {
		return fmt.Errorf("yapılandırma geçersiz:\n- %s", strings.Join(problems, "\n- "))
	}
	return nil
}

func validateURL(name, raw string, requireHTTPS bool) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%s boş olmamalı. Düzeltmek için: gsbwifi-alive settings init", name)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("%s geçerli bir URL değil: %w. Düzeltmek için: gsbwifi-alive settings init", name, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("%s http veya https kullanmalı. Düzeltmek için: gsbwifi-alive settings init", name)
	}
	if parsed.Host == "" {
		return fmt.Errorf("%s bir sunucu adı içermeli. Düzeltmek için: gsbwifi-alive settings init", name)
	}
	if requireHTTPS && parsed.Scheme != "https" {
		return fmt.Errorf("%s https kullanmalı: kimlik bilgileri düz metin gönderilmez. Düzeltmek için: gsbwifi-alive settings init", name)
	}
	return nil
}

// IsPlaceholderSecret reports whether a value looks like an unset template
// secret. Exported for CLI helpers.
func IsPlaceholderSecret(value string) bool { return isPlaceholder(value) }

func isPlaceholder(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}
	upper := strings.ToUpper(trimmed)
	if strings.HasPrefix(upper, "BURAYA_") {
		return true
	}
	for _, marker := range []string{"CHANGE_ME", "YOUR_", "<", "PLACEHOLDER", "XXX"} {
		if strings.Contains(upper, marker) {
			return true
		}
	}
	return false
}

// ConfigFileName is the default configuration file name inside ConfigDir.
const ConfigFileName = "config.yaml"

// DotEnvFileName is the credential file name inside ConfigDir.
const DotEnvFileName = ".env"

// NewPathsFor returns a Paths value rooted at the supplied directory. It is
// primarily useful for tests and embedding.
func NewPathsFor(root string) Paths {
	return buildPaths(
		filepath.Join(root, "config"),
		filepath.Join(root, "state"),
		filepath.Join(root, "state", "logs"),
	)
}
