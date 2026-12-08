//go:build !windows

package cli

import "os"

func renameReplace(oldPath, newPath string) error {
	return os.Rename(oldPath, newPath)
}
