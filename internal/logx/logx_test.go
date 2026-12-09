package logx

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// makeTC builds a checksum-valid 11-digit number at runtime so that no valid
// T.C. Kimlik No literal is ever committed to the repository.
func makeTC(first9 string) string {
	digits := make([]int, 0, 11)
	for _, r := range first9 {
		digits = append(digits, int(r-'0'))
	}
	odd, even := 0, 0
	for i := 0; i < 9; i++ {
		if i%2 == 0 {
			odd += digits[i]
		} else {
			even += digits[i]
		}
	}
	d10 := ((odd*7-even)%10 + 10) % 10
	digits = append(digits, d10)
	sum := 0
	for _, d := range digits {
		sum += d
	}
	digits = append(digits, sum%10)
	out := ""
	for _, d := range digits {
		out += string(rune('0' + d))
	}
	return out
}

var validTC = makeTC("100000001")

func TestSecretFormatting(t *testing.T) {
	secret := Secret(validTC)
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		got := fmt.Sprintf(format, secret)
		if got != "***" {
			t.Errorf("%s rendered %q, want ***", format, got)
		}
		if strings.Contains(got, validTC) {
			t.Errorf("%s leaked the secret", format)
		}
	}

	var buf bytes.Buffer
	logger, closeFn, err := Setup(SetupOptions{Version: "test", Stderr: &buf, Verbose: true})
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("login", "tc", secret, "message", "tc="+validTC)
	if err := closeFn(); err != nil {
		t.Fatal(err)
	}
	output := buf.String()
	if strings.Contains(output, validTC) {
		t.Fatalf("logger leaked TC: %s", output)
	}
	if !strings.Contains(output, "***") {
		t.Fatalf("logger did not mask: %s", output)
	}
}

func TestValidTC(t *testing.T) {
	if !ValidTC(validTC) {
		t.Fatalf("%s should be valid", validTC)
	}
	for _, invalid := range []string{"", "123", "00000000000", "10000000147", "1000000014a", "010000000146"} {
		if ValidTC(invalid) {
			t.Errorf("%q should be invalid", invalid)
		}
	}
}

func TestMaskTC(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"tc=" + validTC, "tc=***"},
		{"tc 10000000147", "tc 10000000147"},
		{"time 20261208021500", "time 20261208021500"},
		{"id 12345678901 should stay", "id 12345678901 should stay"},
		{"x" + validTC + "y", "x***y"},
		{"two " + validTC + " and " + validTC, "two *** and ***"},
	}
	for _, tc := range cases {
		if got := MaskTC(tc.in); got != tc.want {
			t.Errorf("MaskTC(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRotateWriter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	writer, err := NewRotateWriter(path, 100, 3)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if _, err := writer.Write(bytes.Repeat([]byte("a"), 60)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 files with maxFiles=3, got %d", len(entries))
	}
	for _, name := range []string{"app.log", "app.log.1", "app.log.2"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("expected %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "app.log.3")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("app.log.3 should not exist")
	}
}

func TestConsoleDefaultsToWarn(t *testing.T) {
	var buf bytes.Buffer
	logger, closeFn, err := Setup(SetupOptions{Version: "test", Stderr: &buf})
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("hidden-info")
	logger.Warn("shown-warn")
	if err := closeFn(); err != nil {
		t.Fatal(err)
	}
	output := buf.String()
	if strings.Contains(output, "hidden-info") {
		t.Fatalf("info must not reach the console by default: %s", output)
	}
	if !strings.Contains(output, "shown-warn") {
		t.Fatalf("warn must reach the console: %s", output)
	}
}

func TestSetupFormatsRFC3339AndMasks(t *testing.T) {
	var buf bytes.Buffer
	logger, closeFn, err := Setup(SetupOptions{Version: "test", Stderr: &buf, Verbose: true})
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("hello", "tc", validTC)
	if err := closeFn(); err != nil {
		t.Fatal(err)
	}

	output := buf.String()
	timePattern := regexp.MustCompile(`time=\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(Z|[+-]\d{2}:\d{2})`)
	if !timePattern.MatchString(output) {
		t.Fatalf("time is not RFC3339: %s", output)
	}
	for _, key := range []string{"app=gsbwifi-alive", "version=test", "os=", "arch="} {
		if !strings.Contains(output, key) {
			t.Fatalf("missing %s in %s", key, output)
		}
	}
	if strings.Contains(output, validTC) {
		t.Fatal("TC leaked")
	}
}

func TestParseLevel(t *testing.T) {
	cases := map[string]string{
		"":        "INFO",
		"info":    "INFO",
		"debug":   "DEBUG",
		"warn":    "WARN",
		"warning": "WARN",
		"error":   "ERROR",
		"bogus":   "INFO",
	}
	for in, want := range cases {
		if got := ParseLevel(in).String(); got != want {
			t.Fatalf("ParseLevel(%q)=%s want %s", in, got, want)
		}
	}
}

func TestRedactorStandardDeterministicPerExport(t *testing.T) {
	secrets := []string{validTC, "supersecret"}
	input := "tc " + validTC + " pass supersecret host mfmx-arch mac aa:bb:cc:dd:ee:ff ip 192.168.1.5 ip6 2001:db8::1 mail a@b.com"

	first, err := NewRedactor(RedactStandard, secrets)
	if err != nil {
		t.Fatal(err)
	}
	first.AddLiteral("hostname", "mfmx-arch")
	out1 := first.Redact(input)
	out2 := first.Redact(input)
	if out1 != out2 {
		t.Fatalf("same redactor must be deterministic:\n%s\n%s", out1, out2)
	}
	for _, leaked := range []string{validTC, "supersecret", "mfmx-arch", "aa:bb:cc:dd:ee:ff", "192.168.1.5", "2001:db8::1", "a@b.com"} {
		if strings.Contains(out1, leaked) {
			t.Fatalf("%q leaked in %s", leaked, out1)
		}
	}
	if !strings.Contains(out1, "[redacted:") {
		t.Fatalf("expected hash tokens: %s", out1)
	}

	second, err := NewRedactor(RedactStandard, secrets)
	if err != nil {
		t.Fatal(err)
	}
	second.AddLiteral("hostname", "mfmx-arch")
	if second.Redact(input) == out1 {
		t.Fatal("different exports must use different salts")
	}
}

func TestRedactorStrict(t *testing.T) {
	redactor, err := NewRedactor(RedactStrict, []string{validTC})
	if err != nil {
		t.Fatal(err)
	}
	redactor.AddLiteral("user", "mfmx")
	out := redactor.Redact("tc " + validTC + " user mfmx ip 10.0.0.1")
	if strings.Contains(out, "[redacted:") {
		t.Fatalf("strict must not contain hash tokens: %s", out)
	}
	for _, leaked := range []string{validTC, "mfmx", "10.0.0.1"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("%q leaked: %s", leaked, out)
		}
	}
	if !strings.Contains(out, "***") {
		t.Fatalf("expected ***: %s", out)
	}
}

func TestRedactorRejectsUnknownLevel(t *testing.T) {
	if _, err := NewRedactor("loose", nil); err == nil {
		t.Fatal("expected error for unknown level")
	}
}

func TestExportCreatesRedactedZip(t *testing.T) {
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, LogFileName)
	logContent := "user=mfmx tc=" + validTC + " ip=10.0.0.7 mac=aa:bb:cc:dd:ee:ff\n"
	if err := os.WriteFile(logPath, []byte(logContent), 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(t.TempDir(), "bundle.zip")

	created, err := Export(ExportOptions{
		LogDir:   logDir,
		OutPath:  outPath,
		Level:    RedactStandard,
		Yes:      true,
		Summary:  "hostname: mfmx-arch",
		Secrets:  []string{validTC},
		Literals: []Literal{{Kind: "user", Value: "mfmx"}, {Kind: "hostname", Value: "mfmx-arch"}},
		Now:      func() time.Time { return time.Date(2026, 12, 8, 2, 15, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if created != outPath {
		t.Fatalf("unexpected path %s", created)
	}

	var summary, logs string
	reader, err := zip.OpenReader(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		handle, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(handle)
		_ = handle.Close()
		if err != nil {
			t.Fatal(err)
		}
		switch file.Name {
		case "summary.txt":
			summary = string(data)
		case "logs/" + LogFileName:
			logs = string(data)
		default:
			t.Fatalf("unexpected entry %s", file.Name)
		}
	}
	for _, leaked := range []string{validTC, "mfmx", "10.0.0.7", "aa:bb:cc:dd:ee:ff"} {
		if strings.Contains(summary, leaked) || strings.Contains(logs, leaked) {
			t.Fatalf("%q leaked in bundle", leaked)
		}
	}
	if !strings.Contains(logs, "[redacted:") {
		t.Fatalf("expected redacted log content: %s", logs)
	}
	if !strings.Contains(summary, "redact_level: standard") || !strings.Contains(summary, "exported_at: 2026-12-08T02:15:00Z") {
		t.Fatalf("unexpected summary: %s", summary)
	}
}

func TestExportRequiresConfirmation(t *testing.T) {
	logDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(logDir, LogFileName), []byte("log\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(t.TempDir(), "bundle.zip")
	var preview bytes.Buffer

	_, err := Export(ExportOptions{
		LogDir:  logDir,
		OutPath: outPath,
		Level:   RedactStandard,
		Stdin:   strings.NewReader("n\n"),
		Stdout:  &preview,
		Summary: "summary",
	})
	if !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("expected ErrNotConfirmed, got %v", err)
	}
	if _, statErr := os.Stat(outPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("bundle must not be created after cancellation")
	}
	if !strings.Contains(preview.String(), "Destek paketi önizlemesi") {
		t.Fatalf("expected preview output: %s", preview.String())
	}
}
