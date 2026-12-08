package cli

import (
	"fmt"
	"io"
)

func cmdConfigPath(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("config path", stderr)
	configPath := addConfigFlag(fs)
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	fmt.Fprintf(stdout, "config_file  %s\n", paths.ConfigFile)
	fmt.Fprintf(stdout, "env_file     %s\n", paths.EnvFile)
	fmt.Fprintf(stdout, "config_dir   %s\n", paths.ConfigDir)
	return exitOK
}
