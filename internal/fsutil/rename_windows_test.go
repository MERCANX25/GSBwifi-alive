//go:build windows

package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenameReplaceOverwritesTarget(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.tmp")
	newPath := filepath.Join(dir, "target.tmp")
	if err := os.WriteFile(oldPath, []byte("new-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte("old-content"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := renameReplace(oldPath, newPath); err != nil {
		t.Fatalf("renameReplace: %v", err)
	}
	data, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new-content" {
		t.Fatalf("target content = %q", data)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("source should be gone, stat err = %v", err)
	}
}

func TestRenameReplaceMissingSourceFails(t *testing.T) {
	dir := t.TempDir()
	newPath := filepath.Join(dir, "target.tmp")
	if err := os.WriteFile(newPath, []byte("old-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := renameReplace(filepath.Join(dir, "missing.tmp"), newPath); err == nil {
		t.Fatal("expected an error for a missing source")
	}
}
