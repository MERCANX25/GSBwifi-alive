package cli

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
)

func cmdStatus(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("status", stderr)
	configPath := addConfigFlag(fs)
	asJSON := fs.Bool("json", false, "JSON durum yazdır")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}

	status, err := plugin.ReadStatus(paths.StateDir)
	neverRan := false
	if err != nil {
		if !errors.Is(err, plugin.ErrNoState) {
			fmt.Fprintln(stderr, err)
			return exitError
		}
		neverRan = true
		status = plugin.NewStatus(version)
		status.Details.PID = 0
	}
	if status.SchemaVersion == 0 {
		status.SchemaVersion = plugin.SchemaVersion
	}
	if status.Version == "" {
		status.Version = version
	}
	if status.State == "" {
		status.State = plugin.StateDisconnected
	}
	if status.Details.OS == "" {
		status.Details.OS = runtime.GOOS
	}
	if status.Details.Arch == "" {
		status.Details.Arch = runtime.GOARCH
	}
	status.Running = status.EffectiveRunning()

	interval := config.DefaultCheckInterval
	if cfg, cfgErr := config.Load(config.LoadOptions{ConfigFile: *configPath}); cfgErr == nil {
		interval = cfg.CheckInterval
	}
	if status.Stale(time.Now(), interval) {
		status.State = plugin.StateDisconnected
		status.LastError = ""
		status.Details.InternetOnline = false
		status.Details.Stale = true
	}

	if *asJSON {
		if err := writeJSON(stdout, status); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
		return exitOK
	}
	if neverRan {
		fmt.Fprintln(stdout, "Henüz hiç çalıştırılmadı. Başlatmak için: gsbwifi-alive run")
		return exitOK
	}
	printStatus(stdout, status)
	return exitOK
}

func printStatus(w io.Writer, status plugin.Status) {
	internet := yesNo(status.Details.InternetOnline)
	running := yesNo(status.Running)
	target := status.Details.TargetSSID
	if target == "" {
		target = "(filtre yok)"
	}
	lastError := status.LastError
	if lastError == "" {
		lastError = "-"
	}
	fmt.Fprintf(w, "durum          %s\n", status.State)
	fmt.Fprintf(w, "çalışıyor      %s (pid %d)\n", running, status.Details.PID)
	fmt.Fprintf(w, "son kontrol    %s\n", orDash(status.LastCheckAt))
	fmt.Fprintf(w, "ssid           %s (hedef: %s)\n", orDash(status.Details.CurrentSSID), target)
	fmt.Fprintf(w, "internet       %s\n", internet)
	fmt.Fprintf(w, "son giriş      %s\n", orDash(status.Details.LastLoginAt))
	fmt.Fprintf(w, "son hata       %s\n", lastError)
	if status.State == plugin.StateLoginFailed && status.LastError == "invalid_credentials" {
		fmt.Fprintln(w, "Şifre ya da TC yanlış. Düzeltmek için: gsbwifi-alive settings set")
	}
	if status.Details.Stale {
		fmt.Fprintln(w, "Son bilgi bayat (gsbwifi-alive çalışmıyor). Başlatmak için: gsbwifi-alive run")
	}
}

func yesNo(value bool) string {
	if value {
		return "evet"
	}
	return "hayır"
}

func statusExitCode(status plugin.Status) int {
	switch status.State {
	case plugin.StateConnected:
		return exitOK
	case plugin.StateCaptchaRequired, plugin.StateLoginFailed:
		return exitLoginFail
	default:
		return exitDisconnect
	}
}
