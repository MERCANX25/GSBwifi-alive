package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	invalidTC    = "10000000147"
	testPassword = "test-password"
)

// makeTC builds a checksum-valid 11-digit number at runtime so that no valid
// T.C. Kimlik No literal is ever committed to the repository.
func makeTC(first9 string) string {
	digits := make([]int, 0, 11)
	for _, r := range first9 {
		digits = append(digits, int(r-'0'))
	}
	odd, even := 0, 0
	for i := 0; i < 9; i++ {
		if i%2 == 0 {
			odd += digits[i]
		} else {
			even += digits[i]
		}
	}
	d10 := ((odd*7-even)%10 + 10) % 10
	digits = append(digits, d10)
	sum := 0
	for _, d := range digits {
		sum += d
	}
	digits = append(digits, sum%10)
	out := ""
	for _, d := range digits {
		out += string(rune('0' + d))
	}
	return out
}

var validTC = makeTC("100000001")

func TestResolvePathsLinux(t *testing.T) {
	env := map[string]string{"XDG_CONFIG_HOME": "/xdg/config", "XDG_STATE_HOME": "/xdg/state"}
	paths, err := resolvePaths("linux", func(k string) string { return env[k] }, func() (string, error) {
		return "/tmp/u/alice", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if paths.ConfigDir != filepath.Join("/xdg/config", "gsbwifi-alive") {
		t.Fatalf("unexpected config dir: %s", paths.ConfigDir)
	}
	if paths.StateDir != filepath.Join("/xdg/state", "gsbwifi-alive") {
		t.Fatalf("unexpected state dir: %s", paths.StateDir)
	}
	if paths.LogDir != filepath.Join("/xdg/state", "gsbwifi-alive", "logs") {
		t.Fatalf("unexpected log dir: %s", paths.LogDir)
	}
	if paths.ConfigFile != filepath.Join(paths.ConfigDir, "config.yaml") || paths.EnvFile != filepath.Join(paths.ConfigDir, ".env") {
		t.Fatalf("unexpected file paths: %+v", paths)
	}
}

func TestResolvePathsLinuxDefaults(t *testing.T) {
	paths, err := resolvePaths("linux", func(string) string { return "" }, func() (string, error) {
		return "/tmp/u/alice", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if paths.ConfigDir != filepath.FromSlash("/tmp/u/alice/.config/gsbwifi-alive") {
		t.Fatalf("unexpected config dir: %s", paths.ConfigDir)
	}
	if paths.StateDir != filepath.FromSlash("/tmp/u/alice/.local/state/gsbwifi-alive") {
		t.Fatalf("unexpected state dir: %s", paths.StateDir)
	}
}

func TestResolvePathsDarwin(t *testing.T) {
	paths, err := resolvePaths("darwin", func(string) string { return "" }, func() (string, error) {
		return "/tmp/u/alice", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if paths.ConfigDir != filepath.FromSlash("/tmp/u/alice/Library/Application Support/gsbwifi-alive") {
		t.Fatalf("unexpected config dir: %s", paths.ConfigDir)
	}
	if paths.LogDir != filepath.FromSlash("/tmp/u/alice/Library/Logs/gsbwifi-alive") {
		t.Fatalf("unexpected log dir: %s", paths.LogDir)
	}
}

func TestResolvePathsWindows(t *testing.T) {
	env := map[string]string{
		"APPDATA":      `C:\data\alice\AppData\Roaming`,
		"LOCALAPPDATA": `C:\data\alice\AppData\Local`,
	}
	paths, err := resolvePaths("windows", func(k string) string { return env[k] }, func() (string, error) {
		return "", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if paths.ConfigDir != filepath.Join(env["APPDATA"], "gsbwifi-alive") {
		t.Fatalf("unexpected config dir: %s", paths.ConfigDir)
	}
	if paths.LogDir != filepath.Join(env["LOCALAPPDATA"], "gsbwifi-alive", "logs") {
		t.Fatalf("unexpected log dir: %s", paths.LogDir)
	}
}

func TestLoadPriority(t *testing.T) {
	root := t.TempDir()
	paths := NewPathsFor(root)
	if err := os.MkdirAll(paths.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	yamlBody := "portal:\n  login_url: https://yaml.example/login\ncheck_interval: 90\n"
	if err := os.WriteFile(paths.ConfigFile, []byte(yamlBody), 0o600); err != nil {
		t.Fatal(err)
	}
	dotEnvBody := strings.Join([]string{
		"GSBWIFI_LOGIN_URL=https://dotenv.example/login",
		"GSBWIFI_TC_KIMLIK=" + validTC,
		`GSBWIFI_SIFRE="` + testPassword + `"`,
	}, "\n")
	if err := os.WriteFile(paths.EnvFile, []byte(dotEnvBody), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(LoadOptions{Paths: &paths, Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Portal.LoginURL != "https://dotenv.example/login" {
		t.Fatalf(".env should override yaml, got %s", cfg.Portal.LoginURL)
	}
	if cfg.Credentials.TCKimlik != validTC || cfg.Credentials.Sifre != testPassword {
		t.Fatalf("credentials not loaded from .env: %+v", cfg.Credentials)
	}
	if cfg.CheckInterval != 90*time.Second {
		t.Fatalf("yaml interval not loaded: %v", cfg.CheckInterval)
	}

	cfg, err = Load(LoadOptions{Paths: &paths, Environ: []string{
		"GSBWIFI_LOGIN_URL=https://env.example/login",
		"GSBWIFI_CHECK_INTERVAL=30",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Portal.LoginURL != "https://env.example/login" {
		t.Fatalf("process env should win, got %s", cfg.Portal.LoginURL)
	}
	if cfg.CheckInterval != 30*time.Second {
		t.Fatalf("env interval should win, got %v", cfg.CheckInterval)
	}
}

func TestLoadIgnoresWorkingDirectoryDotEnv(t *testing.T) {
	root := t.TempDir()
	paths := NewPathsFor(root)
	if err := os.MkdirAll(paths.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}

	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, ".env"), []byte("GSBWIFI_TC_KIMLIK="+validTC+"\nGSBWIFI_SIFRE=leak\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)

	cfg, err := Load(LoadOptions{Paths: &paths, Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Credentials.TCKimlik != "" || cfg.Credentials.Sifre != "" {
		t.Fatalf("CWD .env must be ignored, got %+v", cfg.Credentials)
	}
}

func TestLoadExplicitMissingConfigFails(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.yaml")
	if _, err := Load(LoadOptions{ConfigFile: missing, Environ: []string{}}); err == nil {
		t.Fatal("expected error for explicitly configured missing file")
	}
}

func TestLoadInvalidIntervalEnv(t *testing.T) {
	_, err := Load(LoadOptions{Environ: []string{"GSBWIFI_CHECK_INTERVAL=abc"}})
	if err == nil || !strings.Contains(err.Error(), "GSBWIFI_CHECK_INTERVAL") {
		t.Fatalf("expected interval parse error, got %v", err)
	}
}

func TestValidate(t *testing.T) {
	base := func() *Config {
		cfg := Defaults()
		cfg.Credentials = Credentials{TCKimlik: validTC, Sifre: testPassword}
		return cfg
	}

	if err := base().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"tc placeholder", func(c *Config) { c.Credentials.TCKimlik = "BURAYA_TC_YAZIN" }, "GSBWIFI_TC_KIMLIK ayarlı değil"},
		{"tc checksum", func(c *Config) { c.Credentials.TCKimlik = invalidTC }, "11 haneli geçerli"},
		{"password placeholder", func(c *Config) { c.Credentials.Sifre = "BURAYA_SIFRE_YAZIN" }, "GSBWIFI_SIFRE ayarlı değil"},
		{"interval", func(c *Config) { c.CheckInterval = 4 * time.Second }, "check_interval"},
		{"http login", func(c *Config) { c.Portal.LoginURL = "http://wifi.gsb.gov.tr/login" }, "https kullanmalı"},
		{"bad test url", func(c *Config) { c.Portal.TestURL = "not a url" }, "portal.test_url"},
		{"empty field", func(c *Config) { c.Portal.UsernameField = " " }, "username_field"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			tc.mutate(cfg)
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q in error, got %v", tc.want, err)
			}
		})
	}
}

func TestSecretsAndWarnings(t *testing.T) {
	root := t.TempDir()
	paths := NewPathsFor(root)
	if err := os.MkdirAll(paths.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.EnvFile, []byte("GSBWIFI_SIFRE=x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Defaults()
	cfg.Paths = paths
	cfg.Credentials = Credentials{TCKimlik: validTC, Sifre: testPassword}

	secrets := cfg.Secrets()
	if len(secrets) != 2 {
		t.Fatalf("expected two secrets, got %v", secrets)
	}
	if runtime.GOOS == "windows" {
		return // permission bits are not ACLs; Windows warnings live in internal/cli.
	}
	if warnings := cfg.Warnings(); len(warnings) != 1 || !strings.Contains(warnings[0], "readable by other users") {
		t.Fatalf("expected permission warning, got %v", warnings)
	}
}

func TestParseDotEnvValue(t *testing.T) {
	cases := map[string]string{
		`"a b"`:         "a b",
		`'a b'`:         "a b",
		`plain # yorum`: "plain",
		`"line\nnext"`:  "line\nnext",
	}
	for input, want := range cases {
		if got := parseDotEnvValue(input); got != want {
			t.Errorf("parseDotEnvValue(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestNewPathsFor(t *testing.T) {
	paths := NewPathsFor("/tmp/root")
	if paths.EnvFile != filepath.Join("/tmp/root", "config", ".env") {
		t.Fatalf("unexpected env file: %s", paths.EnvFile)
	}
	if paths.LogDir != filepath.Join("/tmp/root", "state", "logs") {
		t.Fatalf("unexpected log dir: %s", paths.LogDir)
	}
}
