package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

// newPortalClient builds the portal client; tests replace it to inject a
// TLS test server.
var newPortalClient = portal.New

func cmdCheck(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("check", stderr)
	configPath := addConfigFlag(fs)
	logLevel := fs.String("log-level", "", "log seviyesi (debug, info, warn, error)")
	asJSON := fs.Bool("json", false, "JSON raporu yazdır")
	testLogin := fs.Bool("test-login", false, "gerçek portal girişi dene")
	testLogout := fs.Bool("test-logout", false, "gerçek portal çıkışı dene")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	cfg, logger, closeLog := prepareDiagnostics(*configPath, *logLevel, "check", stderr)
	if cfg == nil {
		return exitError
	}
	if closeLog != nil {
		defer closeLog()
	}
	report := newCheckReport(cfg)
	started := time.Now()
	checkID := "check-1"
	defer beginCheck(logger, checkID, cfg, *testLogin, *testLogout, started, report)()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	checkConfig(cfg, report, logger, checkID)
	checkSSID(ctx, report, logger, checkID)
	client := checkPortal(ctx, cfg, report, logger, checkID)

	if (*testLogin || *testLogout) && client == nil {
		fmt.Fprintln(stderr, "portal istemcisi oluşturulamadığı için test isteği yapılamadı")
		return exitError
	}
	if *testLogin {
		if code := runTestLogin(ctx, client, cfg, report, logger, checkID, stderr); code != exitOK {
			return code
		}
	}
	if *testLogout {
		if code := runTestLogout(ctx, client, report, logger, checkID, stderr); code != exitOK {
			return code
		}
	}

	if *asJSON {
		if err := writeJSON(stdout, report); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
	} else {
		printCheck(stdout, report)
	}
	return checkExitCode(*report)
}
