package config

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestPluginYAMLMatchesProgramContract(t *testing.T) {
	data, err := os.ReadFile("../../plugin.yaml")
	if err != nil {
		t.Fatalf("read plugin.yaml: %v", err)
	}
	var doc struct {
		Platforms    []string `yaml:"platforms"`
		ConfigSchema map[string]struct {
			Type string `yaml:"type"`
		} `yaml:"config_schema"`
		Actions []struct {
			ID  string   `yaml:"id"`
			Cmd []string `yaml:"cmd"`
		} `yaml:"actions"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("parse plugin.yaml: %v", err)
	}

	if len(doc.Platforms) != 1 || doc.Platforms[0] != "linux" {
		t.Fatalf("platforms must be [linux] until real-device tests exist, got %v", doc.Platforms)
	}

	known := map[string]bool{}
	for _, key := range KnownEnvKeys() {
		known[key] = true
	}
	for key := range doc.ConfigSchema {
		if !known[key] {
			t.Errorf("config_schema key %q is not read by config.Load", key)
		}
	}

	for _, action := range doc.Actions {
		if action.ID != "export-logs" {
			continue
		}
		hasYes := false
		for _, arg := range action.Cmd {
			if arg == "--yes" {
				hasYes = true
			}
		}
		if !hasYes {
			t.Error("export-logs action must pass --yes for non-interactive runs")
		}
	}
}
