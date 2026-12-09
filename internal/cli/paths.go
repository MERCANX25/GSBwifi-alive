package cli

import (
	"fmt"
	"io"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
)

func cmdPaths(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("paths", stderr)
	configPath := addConfigFlag(fs)
	asJSON := fs.Bool("json", false, "JSON yolları yazdır")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	public := plugin.FromConfig(paths)

	if *asJSON {
		if err := writeJSON(stdout, public); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
		return exitOK
	}
	fmt.Fprintf(stdout, "config_dir   %s\n", public.ConfigDir)
	fmt.Fprintf(stdout, "config_file  %s\n", public.ConfigFile)
	fmt.Fprintf(stdout, "env_file     %s\n", public.EnvFile)
	fmt.Fprintf(stdout, "state_dir    %s\n", public.StateDir)
	fmt.Fprintf(stdout, "log_dir      %s\n", public.LogDir)
	fmt.Fprintf(stdout, ".env         %s\n", existsLabel(public.EnvFile))
	fmt.Fprintf(stdout, "config.yaml  %s\n", existsLabel(public.ConfigFile))
	return exitOK
}
