package main

import (
	"os"
	"strings"
	"testing"
)

func TestMainPackageOnlyContainsThinEntrypoint(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		if name != "main.go" {
			t.Fatalf("cmd/gsbwifi-alive contains non-entrypoint Go file %s; move implementation into internal packages", name)
		}
	}
}
