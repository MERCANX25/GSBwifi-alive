package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/fsutil"
)

func testValidTC(t *testing.T) string {
	t.Helper()
	digits := []int{1, 0, 0, 0, 0, 0, 0, 0, 1}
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
	for _, d := range digits[:10] {
		sum += d
	}
	digits = append(digits, sum%10)
	var b strings.Builder
	for _, d := range digits {
		b.WriteString(strconv.Itoa(d))
	}
	return b.String()
}

func TestUpsertDotEnvPreservesUnrelatedValuesAndUpdatesCredentials(t *testing.T) {
	original := strings.Join([]string{
		"# local secrets",
		"GSBWIFI_LOG_LEVEL=debug",
		"GSBWIFI_TC_KIMLIK=old",
		"GSBWIFI_SIFRE=old-secret",
		"OTHER=value",
	}, "\n") + "\n"
	updated := upsertDotEnv(original, map[string]string{
		"GSBWIFI_TC_KIMLIK": "new-tc",
		"GSBWIFI_SIFRE":     `pa ss#"word\sample`,
	})

	for _, want := range []string{"# local secrets", "GSBWIFI_LOG_LEVEL=debug", "OTHER=value", "GSBWIFI_TC_KIMLIK=new-tc"} {
		if !strings.Contains(updated, want) {
			t.Fatalf("updated .env missing %q:\n%s", want, updated)
		}
	}
	if strings.Contains(updated, "old-secret") || strings.Contains(updated, "GSBWIFI_SIFRE=old") {
		t.Fatalf("old credentials were not replaced:\n%s", updated)
	}
	if !strings.Contains(updated, `GSBWIFI_SIFRE="pa ss#\"word\\sample"`) {
		t.Fatalf("password was not quoted safely:\n%s", updated)
	}
}

func TestConfigSetWritesOnlyPrivateEnvAndMasksSecrets(t *testing.T) {
	dir := t.TempDir()
	configFile := filepath.Join(dir, "config.yaml")
	envFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(envFile, []byte("GSBWIFI_LOG_LEVEL=debug\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	validTC := testValidTC(t)
	password := "S3cret! pass"
	var stdout, stderr bytes.Buffer
	code := cmdConfigSetCredentials([]string{
		"--config", configFile,
		"--tc", validTC,
		"--password", password,
	}, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("cmdConfigSetCredentials = %d, stderr=%s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), password) || strings.Contains(stdout.String(), validTC) {
		t.Fatalf("secret leaked in output: %s", stdout.String())
	}

	data, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{"GSBWIFI_LOG_LEVEL=debug", "GSBWIFI_TC_KIMLIK=" + validTC, "GSBWIFI_SIFRE=\"S3cret! pass\""} {
		if !strings.Contains(content, want) {
			t.Fatalf(".env missing %q:\n%s", want, content)
		}
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(envFile)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf(".env mode = %04o, want 0600", info.Mode().Perm())
		}
	}
}

func TestWriteFile0600ReplacesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fsutil.WriteFileAtomic(path, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Fatalf("data = %q, want new", data)
	}
}

func TestParseDotEnvValueLooseRoundTripsQuotedValues(t *testing.T) {
	for _, want := range []string{
		`p@ss\word`,
		`ends-with\`,
		`\\double`,
		`three\\\backslashes`,
		`a\nb`,
		`quote"inside`,
		`pa ss#"word\sample`,
		"tab\tand\nnewline",
	} {
		got := parseDotEnvValueLoose(quoteDotEnvValue(want))
		if got != want {
			t.Fatalf("round trip of %q = %q", want, got)
		}
	}
}

func TestConfigSetTCOnlyKeepsPasswordWithBackslash(t *testing.T) {
	isolateEnvironment(t)
	dir := t.TempDir()
	configFile := filepath.Join(dir, "config.yaml")
	validTC := testValidTC(t)
	password := `p@ss\word`

	var stdout, stderr bytes.Buffer
	if code := cmdConfigSetCredentials([]string{"--config", configFile, "--tc", validTC, "--password", password}, &stdout, &stderr); code != exitOK {
		t.Fatalf("first set = %d, stderr=%s", code, stderr.String())
	}
	for i := 0; i < 2; i++ {
		stdout.Reset()
		stderr.Reset()
		if code := cmdConfigSetCredentials([]string{"--config", configFile, "--tc", validTC}, &stdout, &stderr); code != exitOK {
			t.Fatalf("tc-only set #%d = %d, stderr=%s", i+1, code, stderr.String())
		}
	}

	paths, err := config.ResolvePaths(configFile)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(config.LoadOptions{Paths: &paths, Environ: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Credentials.Sifre != password {
		t.Fatalf("password after tc-only updates = %q, want %q", cfg.Credentials.Sifre, password)
	}
}
