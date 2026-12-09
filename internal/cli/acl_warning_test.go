package cli

import (
	"path/filepath"
	"testing"
)

func TestOutsideDir(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		name string
		file string
		dir  string
		want bool
	}{
		{"same directory", filepath.Join(root, "x.env"), root, false},
		{"nested", filepath.Join(root, "sub", "x.env"), root, false},
		{"other directory", filepath.Join(t.TempDir(), "x.env"), root, true},
		{"empty dir", filepath.Join(root, "x.env"), "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := outsideDir(tc.file, tc.dir); got != tc.want {
				t.Fatalf("outsideDir(%q, %q) = %t, want %t", tc.file, tc.dir, got, tc.want)
			}
		})
	}
}
