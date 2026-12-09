package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPromptSecretRejectsNonTerminal(t *testing.T) {
	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open devnull: %v", err)
	}
	t.Cleanup(func() { _ = file.Close() })

	prompt := newPrompter(file, io.Discard)
	if _, err := prompt.secret("şifre: "); !errors.Is(err, errNotTerminal) {
		t.Fatalf("secret error = %v, want errNotTerminal", err)
	}
	if _, err := prompt.secretConfirmed("şifre: ", "tekrar: "); !errors.Is(err, errNotTerminal) {
		t.Fatalf("secretConfirmed error = %v, want errNotTerminal", err)
	}
}

func TestSetCredentialsNonTerminalSingleLineError(t *testing.T) {
	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open devnull: %v", err)
	}
	t.Cleanup(func() { _ = file.Close() })

	root := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := setCredentials(
		[]string{"--config", filepath.Join(root, "config.yaml")},
		file, &stdout, &stderr,
	)
	if code != exitError {
		t.Fatalf("exit code = %d, want %d", code, exitError)
	}
	message := stderr.String()
	if strings.Count(strings.TrimRight(message, "\n"), "\n") != 0 {
		t.Fatalf("error must be a single line, got %q", message)
	}
	if !strings.Contains(message, "terminalde") {
		t.Fatalf("error does not guide the user: %q", message)
	}
	if strings.TrimSpace(stdout.String()) != "" {
		t.Fatalf("stdout must stay empty before input, got %q", stdout.String())
	}
}
