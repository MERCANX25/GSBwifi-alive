package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// version is set by Main from the command entrypoint release metadata.
var version = "0.1.1"

// Exit codes shared by the CLI and documented in README.
const (
	exitOK         = 0
	exitError      = 1
	exitLoginFail  = 2
	exitDisconnect = 3
)

func Main(appVersion string, args []string, stdout, stderr io.Writer) int {
	if appVersion != "" {
		version = appVersion
	}
	code := run(args, stdout, stderr)
	maybePauseBeforeExit(args, code)
	return code
}

func run(args []string, stdout, stderr io.Writer) int {
	verboseLogging = false
	args = extractVerbose(args)
	if len(args) == 0 {
		if isInteractiveTerminal() {
			return cmdInteractiveLaunch(stdout, stderr)
		}
		// No args + no terminal (piped/CI/desktop without TTY): the protection
		// loop needs a real terminal; point the user at the launchers.
		fmt.Fprintln(stderr, "Bu program bir terminalde çalışmalı; çift tıklamak için paketteki gsbwifi-alive-launcher.sh / .command / .cmd dosyasını kullanın.")
		return exitError
	}

	switch args[0] {
	case "help", "-h", "--help":
		printUsage(stdout)
		return exitOK
	case "version", "--version", "-V":
		fmt.Fprintf(stdout, "gsbwifi-alive %s\n", version)
		return exitOK
	}

	if strings.HasPrefix(args[0], "-") {
		return runLegacy(args, stdout, stderr)
	}

	switch args[0] {
	case "run":
		return cmdRun(args[1:], stdout, stderr)
	case "once":
		return cmdOnce(args[1:], stdout, stderr)
	case "status":
		return cmdStatus(args[1:], stdout, stderr)
	case "logout":
		return cmdLogout(args[1:], stdout, stderr)
	case "check":
		return cmdCheck(args[1:], stdout, stderr)
	case "paths":
		return cmdPaths(args[1:], stdout, stderr)
	case "logs":
		return cmdLogs(args[1:], stdout, stderr)
	case "config", "settings":
		if args[0] == "settings" && len(args[1:]) == 0 {
			return cmdConfig([]string{"show"}, stdout, stderr)
		}
		return cmdConfig(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "bilinmeyen komut: %s\n\n", args[0])
		printUsage(stderr)
		return exitError
	}
}

func runLegacy(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gsbwifi-alive", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { printUsage(stderr) }

	var daemonFlag, onceFlag, statusFlag, logoutFlag, versionFlag bool
	var configPath string
	fs.BoolVar(&daemonFlag, "daemon", false, "run as daemon")
	fs.BoolVar(&daemonFlag, "d", false, "run as daemon")
	fs.BoolVar(&onceFlag, "once", false, "run a single check")
	fs.BoolVar(&onceFlag, "o", false, "run a single check")
	fs.BoolVar(&statusFlag, "status", false, "show status")
	fs.BoolVar(&statusFlag, "s", false, "show status")
	fs.BoolVar(&logoutFlag, "logout", false, "log out")
	fs.BoolVar(&logoutFlag, "l", false, "log out")
	fs.BoolVar(&versionFlag, "version", false, "print version")
	fs.BoolVar(&versionFlag, "V", false, "print version")
	fs.StringVar(&configPath, "config", "", "path to config.yaml")
	fs.StringVar(&configPath, "c", "", "path to config.yaml")

	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	if versionFlag {
		fmt.Fprintf(stdout, "gsbwifi-alive %s\n", version)
		return exitOK
	}

	subArgs := []string{}
	if configPath != "" {
		subArgs = append(subArgs, "--config", configPath)
	}
	switch {
	case statusFlag:
		return cmdStatus(subArgs, stdout, stderr)
	case logoutFlag:
		return cmdLogout(subArgs, stdout, stderr)
	case daemonFlag:
		return cmdRun(subArgs, stdout, stderr)
	case onceFlag:
		return cmdOnce(subArgs, stdout, stderr)
	default:
		// The Python client defaulted to a single check.
		return cmdOnce(subArgs, stdout, stderr)
	}
}

// extractVerbose removes -v/--verbose from args and enables console logging.
func extractVerbose(args []string) []string {
	out := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "-v" || arg == "--verbose" {
			verboseLogging = true
			continue
		}
		out = append(out, arg)
	}
	return out
}
