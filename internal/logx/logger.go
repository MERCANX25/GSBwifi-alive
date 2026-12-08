package logx

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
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
	// Level defaults to slog.LevelInfo.
	Level slog.Level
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

	writers := []io.Writer{stderr}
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

	handler := slog.NewTextHandler(io.MultiWriter(writers...), &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey && attr.Value.Kind() == slog.KindTime {
				return slog.String(slog.TimeKey, attr.Value.Time().Format(time.RFC3339))
			}
			return attr
		},
	})

	logger := slog.New(maskingHandler{inner: handler}).With(
		slog.String("version", opts.Version),
		slog.String("os", runtime.GOOS),
		slog.String("arch", runtime.GOARCH),
	)
	return logger, closeFn, setupErr
}
