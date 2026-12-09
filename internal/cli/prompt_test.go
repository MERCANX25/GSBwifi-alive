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

	// Keep the config inside the isolated default directory so the Windows
	// "outside %APPDATA%" ACL warning does not precede the error line.
	configHome, _ := isolateEnvironment(t)
	var stdout, stderr bytes.Buffer
	code := setCredentials(
		[]string{"--config", filepath.Join(configHome, "gsbwifi-alive", "config.yaml")},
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

func TestPromptLineReadsOneLineAndPrintsLabel(t *testing.T) {
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inW.WriteString("hello\r\nworld\n"); err != nil {
		t.Fatal(err)
	}
	if err := inW.Close(); err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	oldStdin, oldStdout := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = inR, outW
	t.Cleanup(func() {
		os.Stdin, os.Stdout = oldStdin, oldStdout
		_ = inR.Close()
		_ = outR.Close()
	})

	value, err := promptLine("name: ")
	if err != nil {
		t.Fatal(err)
	}
	if err := outW.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = oldStdout
	output, err := io.ReadAll(outR)
	if err != nil {
		t.Fatal(err)
	}

	if value != "hello" {
		t.Fatalf("value = %q, want hello", value)
	}
	if string(output) != "name: " {
		t.Fatalf("label output = %q", output)
	}
}

func TestPromptSecretRejectsNonTerminalProcessInput(t *testing.T) {
	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open devnull: %v", err)
	}
	t.Cleanup(func() { _ = file.Close() })

	oldStdin := os.Stdin
	os.Stdin = file
	t.Cleanup(func() { os.Stdin = oldStdin })

	if _, err := promptSecret("şifre: "); !errors.Is(err, errNotTerminal) {
		t.Fatalf("secret error = %v, want errNotTerminal", err)
	}
}
