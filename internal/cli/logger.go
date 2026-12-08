package cli

import (
	"fmt"
	"io"
	"log/slog"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/logx"
)

func openLogger(cfg *config.Config, stderr io.Writer) (*slog.Logger, func() error) {
	return openLoggerComponent(cfg, stderr, "")
}

func openLoggerComponent(cfg *config.Config, stderr io.Writer, component string) (*slog.Logger, func() error) {
	level := logx.ParseLevel(cfg.LogLevel)
	logger, closeFn, err := logx.Setup(logx.SetupOptions{
		Dir:       cfg.Paths.LogDir,
		Version:   version,
		Component: component,
		Level:     level,
		AddSource: level <= slog.LevelDebug,
		Stderr:    stderr,
	})
	if err != nil {
		fmt.Fprintf(stderr, "uyarı: dosya logu açılamadı: %v\n", err)
	}
	return logger, closeFn
}

func warnPermissions(cfg *config.Config, logger *slog.Logger) {
	for _, warning := range cfg.Warnings() {
		logger.Warn("configuration permissions", "warning", warning)
	}
}
