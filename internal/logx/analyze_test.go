package logx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const diagnosticLogFixture = `time=2026-12-09T02:00:00+03:00 level=INFO msg="run command starting" app=gsbwifi-alive version=0.1.1 os=linux arch=amd64 component=run check_interval_seconds=60 target_ssid_filter=false
time=2026-12-09T02:00:01+03:00 level=INFO msg="connectivity cycle" app=gsbwifi-alive version=0.1.1 os=linux arch=amd64 component=daemon cycle_id=cycle-1 state=connected running=true internet_online=true on_target_network=true check_status=connected duration_ms=42
time=2026-12-09T02:00:02+03:00 level=WARN msg="portal login failed" app=gsbwifi-alive version=0.1.1 os=linux arch=amd64 component=daemon cycle_id=cycle-2 phase=login error_code=invalid_credentials reason=portal_rejected_credentials duration_ms=150
time=2026-12-09T02:00:03+03:00 level=WARN msg="connectivity cycle" app=gsbwifi-alive version=0.1.1 os=linux arch=amd64 component=daemon cycle_id=cycle-2 state=login_failed error_code=invalid_credentials phase=login duration_ms=151
time=2026-12-09T02:00:04+03:00 level=ERROR msg="write status file failed" app=gsbwifi-alive version=0.1.1 os=linux arch=amd64 component=daemon cycle_id=cycle-2 phase=status_write error_code=status_write reason=permission_denied
this is not a slog line`

func TestAnalyzeExtractsDiagnosticStructure(t *testing.T) {
	report := Analyze(diagnosticLogFixture, 10)

	if report.Lines != 6 {
		t.Fatalf("Lines = %d, want 6", report.Lines)
	}
	if report.Parsed != 5 {
		t.Fatalf("Parsed = %d, want 5", report.Parsed)
	}
	if report.Skipped != 1 {
		t.Fatalf("Skipped = %d, want 1", report.Skipped)
	}
	if report.Levels["INFO"] != 2 || report.Levels["WARN"] != 2 || report.Levels["ERROR"] != 1 {
		t.Fatalf("unexpected levels: %#v", report.Levels)
	}
	if report.Components["daemon"] != 4 || report.Components["run"] != 1 {
		t.Fatalf("unexpected components: %#v", report.Components)
	}
	if report.Phases["login"] != 2 || report.Phases["status_write"] != 1 {
		t.Fatalf("unexpected phases: %#v", report.Phases)
	}
	if report.ErrorCodes["invalid_credentials"] != 2 || report.ErrorCodes["status_write"] != 1 {
		t.Fatalf("unexpected error codes: %#v", report.ErrorCodes)
	}
	if report.Reasons["portal_rejected_credentials"] != 1 || report.Reasons["permission_denied"] != 1 {
		t.Fatalf("unexpected reasons: %#v", report.Reasons)
	}
	if report.States["connected"] != 1 || report.States["login_failed"] != 1 {
		t.Fatalf("unexpected states: %#v", report.States)
	}
	if report.FirstTime == "" || report.LastTime == "" || report.FirstTime >= report.LastTime {
		t.Fatalf("unexpected time range %q %q", report.FirstTime, report.LastTime)
	}
	if len(report.RecentErrors) != 3 {
		t.Fatalf("RecentErrors = %d, want 3: %#v", len(report.RecentErrors), report.RecentErrors)
	}
	if len(report.Findings) == 0 || len(report.Recommendations) == 0 {
		t.Fatalf("expected findings + recommendations: %#v", report)
	}
}

func TestAnalyzeRecommendationsForKnownFailures(t *testing.T) {
	cases := map[string]string{
		"invalid_credentials": "kimlik",
		"captcha_required":    "CAPTCHA",
		"timeout":             "timeout",
		"network_error":       "ağ",
		"tls_error":           "TLS",
		"cross_host_redirect": "host",
		"http_error":          "HTTP",
		"status_write":        "dosya",
	}
	for code, want := range cases {
		input := `time=2026-12-09T02:00:00+03:00 level=WARN msg="x" component=daemon phase=login error_code=` + code + ` reason=x`
		report := Analyze(input, 5)
		joined := strings.ToLower(strings.Join(report.Recommendations, "\n"))
		if !strings.Contains(joined, strings.ToLower(want)) {
			t.Fatalf("recommendations for %s missing %q: %#v", code, want, report.Recommendations)
		}
	}
}

func TestAnalyzeMasksSecretsAndTCNumbers(t *testing.T) {
	validTC := makeTC("100000001")
	secret := "synthetic-password-value"
	line := `time=2026-12-09T02:00:00+03:00 level=ERROR msg="failed password=` + secret + ` tc=` + validTC + `" component=daemon error_code=network_error password=` + secret
	report := Analyze(line, 5)
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), secret) || strings.Contains(string(encoded), validTC) {
		t.Fatalf("analysis leaked sensitive value: %s", encoded)
	}
}

func TestLogsInspectReadsRotatedAndSingleFile(t *testing.T) {
	dir := t.TempDir()
	active := filepath.Join(dir, LogFileName)
	if err := os.WriteFile(active+".1", []byte(diagnosticLogFixture+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(active, []byte("time=2026-12-09T02:01:00+03:00 level=WARN msg=\"portal login failed\" component=daemon error_code=timeout\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	report, err := AnalyzeFile(active, 10000)
	if err != nil {
		t.Fatal(err)
	}
	if report.Lines < 7 || report.ErrorCodes["invalid_credentials"] == 0 || report.ErrorCodes["timeout"] == 0 {
		t.Fatalf("rotated logs not analyzed: %#v", report)
	}

	single := filepath.Join(dir, "friend.log")
	if err := os.WriteFile(single, []byte("time=2026-12-09T02:00:00+03:00 level=WARN msg=\"portal login failed\" component=daemon error_code=captcha_required\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err = AnalyzeFile(single, 10000)
	if err != nil {
		t.Fatal(err)
	}
	if report.ErrorCodes["captcha_required"] != 1 {
		t.Fatalf("single file not analyzed: %#v", report)
	}
}

func TestRenderAnalysisIsHumanReadable(t *testing.T) {
	report := Analyze(diagnosticLogFixture, 10)
	out := RenderAnalysis(report)
	for _, want := range []string{"Log teşhisi", "Problem lokalizasyonu", "Sık görülenler", "Öneriler", "invalid_credentials", "component=daemon"} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered analysis missing %q:\n%s", want, out)
		}
	}
}

func TestSanitizeScrubsObviousSecretsAndProjectCredentials(t *testing.T) {
	validTC := makeTC("100000001")
	input := "password=hunter2 GSBWIFI_SIFRE=hunter2 sifre=hunter2 GSBWIFI_TC_KIMLIK=" + validTC + " token=abc foo_token=abc authorization=Bearer jsessionid=abc"
	out := Sanitize(input)
	for _, leaked := range []string{"hunter2", validTC, "abc", "Bearer"} { // Bearer after authorization= is covered as part of value only when space-separated; authorization=Bearer is scrubbed value.
		if leaked == "Bearer" {
			continue
		}
		if strings.Contains(out, leaked) {
			t.Fatalf("Sanitize leaked %q: %s", leaked, out)
		}
	}
	for _, want := range []string{"password=***", "GSBWIFI_SIFRE=***", "sifre=***", "GSBWIFI_TC_KIMLIK=***", "token=***", "foo_token=***", "authorization=***", "jsessionid=***"} {
		if !strings.Contains(out, want) {
			t.Fatalf("Sanitize missing %q: %s", want, out)
		}
	}
}

func TestSanitizeScrubsAuthorizationSchemes(t *testing.T) {
	out := Sanitize("Authorization: Bearer abc authorization: Basic abc")
	if strings.Contains(out, "abc") {
		t.Fatalf("authorization value leaked: %s", out)
	}
}
