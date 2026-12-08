package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
)

func cmdConfigShow(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("config show", stderr)
	configPath := addConfigFlag(fs)
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	cfg, loadErr := config.Load(config.LoadOptions{ConfigFile: *configPath})
	if loadErr != nil {
		fmt.Fprintf(stderr, "uyarı: yapılandırma okunamadı: %v\n", loadErr)
		cfg = config.Defaults()
		cfg.Paths = paths
	}
	fmt.Fprintf(stdout, "config_file  %s (%s)\n", paths.ConfigFile, existsLabel(paths.ConfigFile))
	fmt.Fprintf(stdout, "env_file     %s (%s)\n", paths.EnvFile, existsLabel(paths.EnvFile))
	fmt.Fprintf(stdout, "config_dir   %s\n", paths.ConfigDir)
	fmt.Fprintf(stdout, "log_dir      %s\n", paths.LogDir)
	fmt.Fprintf(stdout, "state_dir    %s\n", paths.StateDir)
	fmt.Fprintf(stdout, "tc_kimlik    %s\n", maskedCredential(cfg.Credentials.TCKimlik))
	fmt.Fprintf(stdout, "sifre        %s\n", maskedCredential(cfg.Credentials.Sifre))
	fmt.Fprintf(stdout, "log_level    %s\n", valueOrDefault(cfg.LogLevel, "info"))
	fmt.Fprintf(stdout, "check_interval %ds\n", int(cfg.CheckInterval.Seconds()))
	if cfg.TargetSSID != "" {
		fmt.Fprintf(stdout, "target_ssid  %s\n", cfg.TargetSSID)
	} else {
		fmt.Fprintf(stdout, "target_ssid  (filtre yok)\n")
	}
	fmt.Fprintf(stdout, "login_url    %s\n", cfg.Portal.LoginURL)
	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(stdout, "durum        eksik/geçersiz\n")
		fmt.Fprintf(stdout, "neden        %s\n", strings.ReplaceAll(err.Error(), "\n", "\n  "))
		fmt.Fprintln(stdout, "sonraki adım:")
		fmt.Fprintln(stdout, "  • Kimlik:     gsbwifi-alive settings set")
		fmt.Fprintln(stdout, "  • Ayar:       gsbwifi-alive settings init")
		fmt.Fprintln(stdout, "  • Kontrol:    gsbwifi-alive check")
		fmt.Fprintln(stdout, "  • Log:        gsbwifi-alive logs --tail 100")
		return exitError
	}
	fmt.Fprintf(stdout, "durum        hazır\n")
	fmt.Fprintln(stdout, "sonraki adım: gsbwifi-alive once | run | check --test-login")
	return exitOK
}

func maskedCredential(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "(ayarlı değil)"
	}
	return "*** (ayarlı)"
}

func valueOrDefault(value, def string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return def
	}
	return value
}
