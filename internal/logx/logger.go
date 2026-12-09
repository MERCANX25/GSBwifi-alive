package logx

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// LogFileName is the base name of the active log file.
const LogFileName = "gsbwifi-alive.log"

// SetupOptions configures Setup.
type SetupOptions struct {
	// Dir is the log directory. Empty disables file logging.
	Dir string
	// Version, OS and arch are attached to every record.
	Version string
	// Component identifies the command/runtime emitting logs (run/once/check/...).
	Component string
	// Level defaults to slog.LevelInfo.
	Level slog.Level
	// AddSource includes source file/line for debug/error troubleshooting.
	AddSource bool
	// Verbose mirrors the file log level to the console. By default the console
	// shows only warnings and errors; the file always uses Level.
	Verbose bool
	// Stderr receives a copy of every record. Nil means os.Stderr; use
	// io.Discard to disable console output.
	Stderr io.Writer
	// MaxBytes and MaxFiles configure rotation (defaults 5 MB × 5 files).
	MaxBytes int64
	MaxFiles int
}

// Setup builds a logger that writes RFC3339 text records to stderr and to a
// rotating file. version/os/arch are attached to every line and string values
// are passed through T.C. Kimlik masking.
//
// The returned closer must be called on shutdown. If file logging cannot be
// enabled, a working stderr logger is still returned along with the error.
func Setup(opts SetupOptions) (*slog.Logger, func() error, error) {
	level := opts.Level
	if level == 0 {
		level = slog.LevelInfo
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	writers := []io.Writer(nil)
	closeFn := func() error { return nil }
	var setupErr error

	if opts.Dir != "" {
		if err := os.MkdirAll(opts.Dir, 0o700); err != nil {
			setupErr = err
		} else {
			writer, err := NewRotateWriter(filepath.Join(opts.Dir, LogFileName), opts.MaxBytes, opts.MaxFiles)
			if err != nil {
				setupErr = err
			} else {
				writers = append(writers, writer)
				closeFn = writer.Close
			}
		}
	}

	replaceTime := func(_ []string, attr slog.Attr) slog.Attr {
		if attr.Key == slog.TimeKey && attr.Value.Kind() == slog.KindTime {
			return slog.String(slog.TimeKey, attr.Value.Time().Format(time.RFC3339))
		}
		return attr
	}
	fileOptions := &slog.HandlerOptions{
		Level:       level,
		AddSource:   opts.AddSource,
		ReplaceAttr: replaceTime,
	}
	consoleLevel := slog.LevelWarn
	if opts.Verbose || level <= slog.LevelDebug {
		consoleLevel = level
	}
	consoleOptions := &slog.HandlerOptions{
		Level:       consoleLevel,
		AddSource:   opts.AddSource,
		ReplaceAttr: replaceTime,
	}

	handlers := []slog.Handler{slog.NewTextHandler(stderr, consoleOptions)}
	for _, writer := range writers {
		handlers = append(handlers, slog.NewTextHandler(writer, fileOptions))
	}
	handler := handlers[0]
	if len(handlers) > 1 {
		handler = multiHandler(handlers)
	}

	attrs := []any{
		slog.String("app", "gsbwifi-alive"),
		slog.String("version", opts.Version),
		slog.String("os", runtime.GOOS),
		slog.String("arch", runtime.GOARCH),
	}
	if strings.TrimSpace(opts.Component) != "" {
		attrs = append(attrs, slog.String("component", strings.TrimSpace(opts.Component)))
	}
	logger := slog.New(maskingHandler{inner: handler}).With(attrs...)
	return logger, closeFn, setupErr
}

// ParseLevel converts a user-provided level name to slog.Level.
// Unknown or empty values default to info.
func ParseLevel(value string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// NewDiscardLogger returns a logger that drops all output.
func NewDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// multiHandler forwards every record to each child handler that accepts it.
type multiHandler []slog.Handler

func (m multiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, handler := range m {
		if handler.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (m multiHandler) Handle(ctx context.Context, record slog.Record) error {
	var firstErr error
	for _, handler := range m {
		if !handler.Enabled(ctx, record.Level) {
			continue
		}
		if err := handler.Handle(ctx, record); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (m multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make(multiHandler, len(m))
	for i, handler := range m {
		out[i] = handler.WithAttrs(attrs)
	}
	return out
}

func (m multiHandler) WithGroup(name string) slog.Handler {
	out := make(multiHandler, len(m))
	for i, handler := range m {
		out[i] = handler.WithGroup(name)
	}
	return out
}
