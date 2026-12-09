package logx

import (
	"bytes"
	"strings"
	"testing"
)

func TestSensitiveAttributesAreRedacted(t *testing.T) {
	sensitive := []string{
		"password",
		"sifre",
		"GSBWIFI_SIFRE",
		"authorization",
		"jsessionid",
		"cookie",
		"set-cookie",
		"secret",
		"token",
	}
	var buf bytes.Buffer
	logger, closeFn, err := Setup(SetupOptions{Stderr: &buf, Version: "test", Verbose: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range sensitive {
		logger.Info("sensitive attribute", key, "synthetic-secret-value-for-test")
	}
	if err := closeFn(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, "synthetic-secret-value-for-test") {
		t.Fatalf("sensitive value leaked in logs:\n%s", out)
	}
	for _, key := range sensitive {
		if !strings.Contains(out, key) {
			t.Fatalf("key %q missing from logs:\n%s", key, out)
		}
	}
}
