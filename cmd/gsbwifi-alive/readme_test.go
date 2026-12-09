package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var markdownLinkPattern = regexp.MustCompile(`\]\(([^)]+)\)`)

func TestReadmeTemplateStructureAndLinks(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	requiredSections := []string{
		"1. ", "2. ", "3. ", "4. ", "5. ", "6. ", "7. ", "8. ", "9. ",
	}

	for _, name := range []string{"README.md", "README.tr.md"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			if strings.Contains(text, "\u2014") {
				t.Fatal("README must not contain a long dash")
			}
			if !strings.HasPrefix(text, "# GSBwifi-alive\n") {
				t.Fatal("README must start with the repository name")
			}
			lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
			if len(lines) > 250 {
				t.Fatalf("README has %d lines, want at most 250", len(lines))
			}

			var headings []string
			for _, line := range lines {
				if strings.HasPrefix(line, "## ") {
					headings = append(headings, strings.TrimPrefix(line, "## "))
				}
			}
			if len(headings) != len(requiredSections) {
				t.Fatalf("H2 headings = %v, want nine numbered sections", headings)
			}
			for i, heading := range headings {
				if !strings.HasPrefix(heading, requiredSections[i]) {
					t.Fatalf("heading %d = %q, want prefix %q", i+1, heading, requiredSections[i])
				}
			}

			for _, match := range markdownLinkPattern.FindAllStringSubmatch(text, -1) {
				target := strings.TrimSpace(match[1])
				if target == "" || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") {
					continue
				}
				if strings.Contains(target, " ") {
					target = strings.Fields(target)[0]
				}
				target = strings.Split(target, "#")[0]
				target = strings.Split(target, "?")[0]
				if target == "" {
					continue
				}
				if !strings.HasPrefix(target, ".") && !strings.Contains(target, "/") && !strings.Contains(target, ".") {
					continue
				}
				relative := strings.TrimPrefix(target, "./")
				if strings.HasPrefix(relative, "/") {
					t.Fatalf("absolute link %q", match[1])
				}
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(relative))); err != nil {
					t.Fatalf("relative link %q does not exist: %v", match[1], err)
				}
			}
		})
	}
}
