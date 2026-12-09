package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const envPrefix = "GSBWIFI_"

// readDotEnv parses a dotenv file. A missing file is not an error.
func readDotEnv(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, fmt.Errorf("read env file %s: %w", path, err)
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})

	values := make(map[string]string)
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		values[key] = parseDotEnvValue(strings.TrimSpace(value))
	}
	return values, nil
}

func parseDotEnvValue(value string) string {
	if len(value) >= 2 {
		switch {
		case strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`):
			unquoted := value[1 : len(value)-1]
			replacer := strings.NewReplacer(`\n`, "\n", `\r`, "\r", `\t`, "\t", `\"`, `"`, `\\`, `\`)
			return replacer.Replace(unquoted)
		case strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'"):
			return value[1 : len(value)-1]
		}
	}
	if idx := strings.Index(value, " #"); idx >= 0 {
		value = value[:idx]
	}
	return strings.TrimSpace(value)
}

func environMap(environ []string) map[string]string {
	values := make(map[string]string, len(environ))
	for _, entry := range environ {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		values[key] = value
	}
	return values
}

// KnownEnvKeys lists every GSBWIFI_* environment variable that Load applies.
// plugin.yaml must use exactly these names so NerveDispatch writes settings the
// program actually reads.
func KnownEnvKeys() []string {
	return []string{
		"GSBWIFI_TC_KIMLIK",
		"GSBWIFI_SIFRE",
		"GSBWIFI_TARGET_SSID",
		"GSBWIFI_CHECK_INTERVAL",
		"GSBWIFI_LOGIN_URL",
		"GSBWIFI_LOGOUT_URL",
		"GSBWIFI_TEST_URL",
		"GSBWIFI_USERNAME_FIELD",
		"GSBWIFI_PASSWORD_FIELD",
		"GSBWIFI_SUCCESS_TEXT",
		"GSBWIFI_LOG_LEVEL",
		"GSBWIFI_CONFIG",
	}
}

// applyKey applies one GSBWIFI_* setting to cfg.
func applyKey(cfg *Config, key, value string) error {
	if !strings.HasPrefix(key, envPrefix) {
		return nil
	}
	switch key {
	case "GSBWIFI_TC_KIMLIK":
		cfg.Credentials.TCKimlik = value
	case "GSBWIFI_SIFRE":
		cfg.Credentials.Sifre = value
	case "GSBWIFI_TARGET_SSID":
		cfg.TargetSSID = value
	case "GSBWIFI_CHECK_INTERVAL":
		seconds, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return fmt.Errorf("%s must be an integer number of seconds: %q", key, value)
		}
		cfg.CheckInterval = time.Duration(seconds) * time.Second
	case "GSBWIFI_LOGIN_URL":
		cfg.Portal.LoginURL = value
	case "GSBWIFI_LOGOUT_URL":
		cfg.Portal.LogoutURL = value
	case "GSBWIFI_TEST_URL":
		cfg.Portal.TestURL = value
	case "GSBWIFI_USERNAME_FIELD":
		cfg.Portal.UsernameField = value
	case "GSBWIFI_PASSWORD_FIELD":
		cfg.Portal.PasswordField = value
	case "GSBWIFI_SUCCESS_TEXT":
		cfg.Portal.SuccessText = value
	case "GSBWIFI_LOG_LEVEL":
		cfg.LogLevel = value
	case "GSBWIFI_CONFIG":
		// Handled while resolving paths.
	default:
		// Unknown GSBWIFI_* variables are ignored so that future versions can
		// add settings without breaking older binaries.
	}
	return nil
}

// filePermissionWarnings reports world/group readable secret files. It is a
// no-op on Windows, where ACLs are managed separately (see README).
func filePermissionWarnings(paths ...string) []string {
	if runtime.GOOS == "windows" {
		return nil
	}
	var warnings []string
	for _, path := range paths {
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		if info.Mode().Perm()&0o077 != 0 {
			warnings = append(warnings, fmt.Sprintf("%s is readable by other users (mode %04o); run chmod 600", path, info.Mode().Perm()))
		}
	}
	return warnings
}
