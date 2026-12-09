package cli

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
)

func cmdRun(args []string, stdout, stderr io.Writer) int {
	started := time.Now()
	fs := newFlagSet("run", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log seviyesi (debug, info, warn, error)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	env, code := prepare(prepareOpts{
		configPath: *configPath,
		logLevel:   *logLevel,
		component:  "run",
		allowSetup: true,
		stdout:     stdout,
		stderr:     stderr,
	})
	if code != exitOK {
		return code
	}
	defer func() { _ = env.close() }()

	lock, lockErr := plugin.AcquireLock(env.cfg.Paths.StateDir)
	if lockErr != nil {
		reportLockError(stderr, lockErr, plugin.LockPath(env.cfg.Paths.StateDir))
		return exitError
	}
	defer func() { _ = lock.Release() }()

	return runDaemon(env, stdout, stderr, *configPath, started)
}

func reportLockError(stderr io.Writer, err error, lockPath string) {
	var busy *plugin.AlreadyRunningError
	if errors.As(err, &busy) {
		fmt.Fprintf(stderr, "%s. Durum için: gsbwifi-alive status\n", busy.Error())
		fmt.Fprintf(stderr, "Çalışan bir gsbwifi-alive penceresi yoksa kilit kendiliğinden bırakılmıştır; sorun sürerse silin: %s\n", lockPath)
		return
	}
	fmt.Fprintln(stderr, err)
}
