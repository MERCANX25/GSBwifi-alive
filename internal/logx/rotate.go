package logx

import (
	"fmt"
	"os"
	"sync"
)

const (
	DefaultMaxBytes int64 = 5 * 1024 * 1024
	DefaultMaxFiles       = 5
)

// RotateWriter is a size-based rotating file writer. When the active file
// would exceed maxBytes it is renamed to <name>.1 (shifting older files) and a
// new file is started. At most maxFiles files are kept in total.
type RotateWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	maxFiles int
	file     *os.File
	size     int64
}

// NewRotateWriter opens (or creates) path for appending.
func NewRotateWriter(path string, maxBytes int64, maxFiles int) (*RotateWriter, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	if maxFiles < 2 {
		maxFiles = DefaultMaxFiles
	}
	w := &RotateWriter{path: path, maxBytes: maxBytes, maxFiles: maxFiles}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *RotateWriter) open() error {
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open log file %s: %w", w.path, err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("stat log file %s: %w", w.path, err)
	}
	w.file = file
	w.size = info.Size()
	return nil
}

// Write appends p, rotating first if needed.
func (w *RotateWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file == nil {
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *RotateWriter) rotate() error {
	if w.file != nil {
		if err := w.file.Close(); err != nil {
			return fmt.Errorf("close log file before rotation: %w", err)
		}
		w.file = nil
	}
	for i := w.maxFiles - 1; i >= 1; i-- {
		oldName := fmt.Sprintf("%s.%d", w.path, i)
		if i == w.maxFiles-1 {
			_ = os.Remove(oldName)
			continue
		}
		newName := fmt.Sprintf("%s.%d", w.path, i+1)
		// os.Rename cannot replace an existing file on Windows.
		_ = os.Remove(newName)
		_ = os.Rename(oldName, newName)
	}
	if err := os.Rename(w.path, w.path+".1"); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("rotate log file %s: %w", w.path, err)
	}
	w.size = 0
	return w.open()
}

// Close closes the active file.
func (w *RotateWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}
