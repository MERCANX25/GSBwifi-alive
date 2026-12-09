package cli

import (
	"io"
	"time"
)

func cmdOnce(args []string, stdout, stderr io.Writer) int {
	started := time.Now()
	fs := newFlagSet("once", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log seviyesi (debug, info, warn, error)")
	asJSON := fs.Bool("json", false, "JSON durum yazdır")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	env, code := prepare(prepareOpts{
		configPath: *configPath,
		logLevel:   *logLevel,
		component:  "once",
		allowSetup: !*asJSON,
		stdout:     stdout,
		stderr:     stderr,
	})
	if code != exitOK {
		return code
	}
	defer func() { _ = env.close() }()

	return onceRun(env, *configPath, *asJSON, stdout, stderr, started)
}
