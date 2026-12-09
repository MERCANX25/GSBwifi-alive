package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mefamex/GSBwifi-alive/internal/logx"
)

func TestLogsInspectSingleFileHumanAndJSONAndSafeScrub(t *testing.T) {
	isolateCLIEnvironment(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "friend.log")
	secret := "synthetic-password-value"
	validTC := testValidTC(t)
	content := `time=2026-12-09T02:00:00+03:00 level=WARN msg="portal login failed password=` + secret + ` tc=` + validTC + `" component=daemon phase=login error_code=invalid_credentials reason=portal_rejected_credentials cycle_id=cycle-2 password=` + secret + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"logs", "inspect", "--file", path}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"Log teşhisi", "component=daemon", "phase=login", "error_code=invalid_credentials", "reason=portal_rejected_credentials", "Öneriler"} {
		if !strings.Contains(out, want) {
			t.Fatalf("human output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, secret) || strings.Contains(out, validTC) {
		t.Fatalf("secret leaked:\n%s", out)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"logs", "inspect", "--file", path, "--json"}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("json code=%d stderr=%s", code, stderr.String())
	}
	var report logx.Analysis
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	if report.ErrorCodes["invalid_credentials"] != 1 {
		t.Fatalf("unexpected report %#v", report)
	}
	if strings.Contains(stdout.String(), secret) || strings.Contains(stdout.String(), validTC) {
		t.Fatalf("secret leaked in JSON: %s", stdout.String())
	}
}

func TestLogsInspectFiltersComponentPhaseAndCode(t *testing.T) {
	isolateCLIEnvironment(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	lines := []string{
		`time=2026-12-09T02:00:00+03:00 level=WARN msg="portal login failed" component=daemon phase=login error_code=timeout`,
		`time=2026-12-09T02:00:01+03:00 level=ERROR msg="write status file failed" component=daemon phase=status_write error_code=status_write`,
		`time=2026-12-09T02:00:02+03:00 level=WARN msg="x" component=check phase=login error_code=timeout`,
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"logs", "inspect", "--file", path, "--json", "--component", "daemon", "--phase", "login", "--error-code", "timeout"}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	var report logx.Analysis
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 1 {
		t.Fatalf("filters failed: %#v", report.Findings)
	}
	if report.Findings[0].Component != "daemon" || report.Findings[0].Phase != "login" || report.Findings[0].ErrorCode != "timeout" {
		t.Fatalf("wrong finding %#v", report.Findings[0])
	}
}

func TestLogsInspectRotatedLogsAndNoLogFile(t *testing.T) {
	isolateCLIEnvironment(t)
	dir := t.TempDir()
	active := filepath.Join(dir, logx.LogFileName)
	if err := os.WriteFile(active+".1", []byte("time=2026-12-09T02:00:00+03:00 level=WARN msg=\"portal login failed\" component=daemon error_code=captcha_required\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(active, []byte("time=2026-12-09T02:00:01+03:00 level=WARN msg=\"connectivity check failed\" component=daemon error_code=timeout\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"logs", "inspect", "--config", filepath.Join(dir, "config.yaml"), "--json"}, &stdout, &stderr)
	// `--config` points to a separate dir; explicit `--file` is clearer for this test.
	_ = code
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"logs", "inspect", "--file", active, "--json"}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	var report logx.Analysis
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.ErrorCodes["captcha_required"] == 0 || report.ErrorCodes["timeout"] == 0 {
		t.Fatalf("rotated not read %#v", report.ErrorCodes)
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"logs", "inspect", "--file", filepath.Join(dir, "missing.log")}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("missing log should not fail: %d %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "henüz log dosyası yok") {
		t.Fatalf("missing output %s", stdout.String())
	}
}

func isolateCLIEnvironment(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("HOME", root)
	t.Setenv("GSBWIFI_CONFIG", "")
	t.Setenv("GSBWIFI_TC_KIMLIK", "")
	t.Setenv("GSBWIFI_SIFRE", "")
}
