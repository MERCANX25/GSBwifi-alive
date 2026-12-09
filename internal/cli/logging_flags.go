package cli

import (
	"fmt"
	"strings"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
)

func applyLogLevel(cfg *config.Config, level string) error {
	if strings.TrimSpace(level) == "" {
		return nil
	}
	normalized := strings.ToLower(strings.TrimSpace(level))
	switch normalized {
	case "debug", "info", "warn", "warning", "error":
		cfg.LogLevel = normalized
		if normalized == "debug" {
			verboseLogging = true
		}
	default:
		return fmt.Errorf("log_level must be one of debug, info, warn, error (got %q)", level)
	}
	return nil
}
