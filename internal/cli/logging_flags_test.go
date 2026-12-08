package cli

import (
	"testing"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
)

func TestApplyLogLevelAcceptsSupportedLevelsAndRejectsUnknown(t *testing.T) {
	for _, level := range []string{"debug", "info", "warn", "warning", "error", "WARN", " Error "} {
		cfg := config.Defaults()
		if err := applyLogLevel(cfg, level); err != nil {
			t.Fatalf("applyLogLevel(%q): %v", level, err)
		}
	}
	cfg := config.Defaults()
	if err := applyLogLevel(cfg, "chatty"); err == nil {
		t.Fatal("expected unknown log level to fail")
	}
	if err := applyLogLevel(cfg, ""); err != nil {
		t.Fatalf("empty log level should keep current value: %v", err)
	}
}
