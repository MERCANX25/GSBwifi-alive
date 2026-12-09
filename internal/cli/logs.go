package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/logx"
	"github.com/Mefamex/GSBwifi-alive/internal/netinfo"
	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
)

func cmdLogs(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "inspect" {
		return cmdLogsInspect(args[1:], stdout, stderr)
	}
	fs := newFlagSet("logs", stderr)
	configPath := addConfigFlag(fs)
	export := fs.Bool("export", false, "create an anonymised support bundle")
	redactLevel := fs.String("redact-level", logx.RedactStandard, "standard or strict")
	outPath := fs.String("out", "", "output file for --export")
	yes := fs.Bool("yes", false, "skip the export confirmation prompt")
	tail := fs.Int("tail", 20, "number of log lines to print")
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
		// Broken configuration must not prevent reading logs or building a
		// support bundle.
		fmt.Fprintf(stderr, "uyarı: yapılandırma okunamadı: %v\n", loadErr)
		cfg = config.Defaults()
		cfg.Paths = paths
	}

	if !*export {
		fmt.Fprintf(stdout, "log_dir: %s\n\n", paths.LogDir)
		lines, err := tailLogLines(filepath.Join(paths.LogDir, logx.LogFileName), *tail)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				fmt.Fprintln(stdout, "(henüz log dosyası yok)")
				return exitOK
			}
			fmt.Fprintln(stderr, err)
			return exitError
		}
		for _, line := range lines {
			fmt.Fprintln(stdout, line)
		}
		return exitOK
	}

	if !*yes && !stdinIsTerminal() {
		fmt.Fprintln(stderr, "Etkileşimsiz ortamda onay için --yes gerekir")
		return exitError
	}

	summary := exportSummary(cfg, paths)
	literals := exportLiterals(cfg)
	created, err := logx.Export(logx.ExportOptions{
		LogDir:   paths.LogDir,
		OutPath:  *outPath,
		Level:    *redactLevel,
		Yes:      *yes,
		Summary:  summary,
		Secrets:  cfg.Secrets(),
		Literals: literals,
		Stdin:    os.Stdin,
		Stdout:   stdout,
	})
	if err != nil {
		if errors.Is(err, logx.ErrNotConfirmed) {
			fmt.Fprintln(stderr, "dışa aktarma iptal edildi")
			return exitError
		}
		fmt.Fprintln(stderr, err)
		return exitError
	}
	fmt.Fprintf(stdout, "\npaket oluşturuldu: %s\n", created)
	return exitOK
}

func exportSummary(cfg *config.Config, paths config.Paths) string {
	var b strings.Builder
	fmt.Fprintf(&b, "version: %s\ngo: %s\nos: %s\narch: %s\n", version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "config_dir: %s\nstate_dir: %s\nlog_dir: %s\n", paths.ConfigDir, paths.StateDir, paths.LogDir)
	fmt.Fprintf(&b, "check_interval_seconds: %d\ntarget_ssid_filter: %t\nlog_level: %s\n", int(cfg.CheckInterval/time.Second), cfg.TargetSSID != "", cfg.LogLevel)
	fmt.Fprintf(&b, "login_url: %s\nlogout_url: %s\ntest_url: %s\n", cfg.Portal.LoginURL, cfg.Portal.LogoutURL, cfg.Portal.TestURL)
	fmt.Fprintf(&b, "username_field: %s\npassword_field: %s\n", cfg.Portal.UsernameField, cfg.Portal.PasswordField)
	fmt.Fprintf(&b, "success_text: %s\n", cfg.Portal.SuccessText)
	if status, err := plugin.ReadStatus(paths.StateDir); err == nil {
		fmt.Fprintf(&b, "state: %s\nlast_error: %s\nlast_check_at: %s\n", status.State, status.LastError, status.LastCheckAt)
	}
	return b.String()
}

func exportLiterals(cfg *config.Config) []logx.Literal {
	var literals []logx.Literal
	if hostname, err := os.Hostname(); err == nil {
		literals = append(literals, logx.Literal{Kind: "hostname", Value: hostname})
	}
	if current, err := user.Current(); err == nil {
		literals = append(literals, logx.Literal{Kind: "user", Value: current.Username})
		if current.Username != "" {
			literals = append(literals, logx.Literal{Kind: "user", Value: filepath.Base(current.Username)})
		}
	}
	if name := os.Getenv("USER"); name != "" {
		literals = append(literals, logx.Literal{Kind: "user", Value: name})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if ssid, err := netinfo.DetectCurrentSSID(ctx); err == nil {
		literals = append(literals, logx.Literal{Kind: "ssid", Value: ssid})
	}
	if cfg.TargetSSID != "" {
		literals = append(literals, logx.Literal{Kind: "ssid", Value: cfg.TargetSSID})
	}
	return literals
}

func tailLogLines(path string, count int) ([]string, error) {
	if count <= 0 {
		count = 20
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return lines, nil
}
