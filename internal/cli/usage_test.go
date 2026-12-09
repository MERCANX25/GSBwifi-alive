package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestSettingsSetPasswordFlagListedLast(t *testing.T) {
	var out bytes.Buffer
	if !printCommandHelp(&out, "settings set") {
		t.Fatal("settings set help not found")
	}

	lines := strings.Split(out.String(), "\n")
	var flags []string
	inFlags := false
	for _, line := range lines {
		if strings.TrimSpace(line) == "seçenekler:" {
			inFlags = true
			continue
		}
		if inFlags {
			if strings.TrimSpace(line) == "" {
				break
			}
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "--") {
				flags = append(flags, strings.Fields(trimmed)[0])
			}
		}
	}

	if len(flags) == 0 {
		t.Fatalf("no flags printed in help:\n%s", out.String())
	}
	if got, want := flags[len(flags)-1], "--password"; got != want {
		t.Fatalf("last flag = %q, want %q; all flags %v", got, want, flags)
	}
}
