package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

func cmdLogout(args []string, stdout, stderr io.Writer) int {
	logoutStarted := time.Now()
	fs := newFlagSet("logout", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log seviyesi (debug, info, warn, error)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	env, code := prepare(prepareOpts{
		configPath: *configPath,
		logLevel:   *logLevel,
		component:  "logout",
		stdout:     stdout,
		stderr:     stderr,
	})
	if code != exitOK {
		return code
	}
	defer func() { _ = env.close() }()
	env.log.Info("logout requested", "phase", "logout_started")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := env.portal.Logout(ctx); err != nil {
		code := portal.CodeOf(err)
		env.log.Error("logout failed",
			"phase", "logout",
			"error_code", code,
			"reason", portal.ReasonOf(err),
			"http_status", portal.HTTPStatusOf(err),
			"duration_ms", time.Since(logoutStarted).Milliseconds(),
			"portal_host", env.portal.LoginHost(),
		)
		fmt.Fprintf(stderr, "çıkış başarısız: %s\n", code)
		return exitError
	}
	env.log.Info("logout request sent",
		"phase", "logout",
		"duration_ms", time.Since(logoutStarted).Milliseconds(),
		"portal_host", env.portal.LoginHost(),
	)
	fmt.Fprintln(stdout, "çıkış isteği gönderildi")
	clearDisconnectedStatus(env.cfg, env.log)
	return exitOK
}
