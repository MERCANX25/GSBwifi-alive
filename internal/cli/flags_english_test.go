package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestFlagDescriptionsAreTurkish guards the language rule: user-facing flag
// help is Turkish, while flag names and JSON fields stay English.
func TestFlagDescriptionsAreTurkish(t *testing.T) {
	flagLine := regexp.MustCompile(`fs\.(?:String|Bool|Int|Duration)(?:Var)?\(`)
	quoted := regexp.MustCompile(`"([^"]*)"`)
	englishMarkers := []string{
		"print ", "attempt ", "skip ", "run as", "show status", "log out",
		"path to", "number of", "output file", "machine-readable", "create an ",
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if !flagLine.MatchString(line) {
				continue
			}
			matches := quoted.FindAllStringSubmatch(line, -1)
			if len(matches) == 0 {
				continue
			}
			description := strings.ToLower(matches[len(matches)-1][1])
			checked++
			for _, marker := range englishMarkers {
				if strings.Contains(description, marker) {
					t.Errorf("%s: flag description %q still contains English %q", name, description, marker)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no flag descriptions were checked")
	}
}
