package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Mefamex/GSBwifi-alive/internal/logx"
)

func cmdLogsInspect(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("logs inspect", stderr)
	configPath := addConfigFlag(fs)
	filePath := fs.String("file", "", "tek bir log dosyası veya rotated aktif log yolu")
	asJSON := fs.Bool("json", false, "makine okunur JSON raporu")
	recent := fs.Int("recent", 50, "gösterilecek son sorun sayısı")
	maxBytes := fs.Int64("max-bytes", 10*1024*1024, "okunacak en fazla byte")
	component := fs.String("component", "", "yalnızca component (run, daemon, check, once, logout...)")
	phase := fs.String("phase", "", "yalnızca phase (portal_check, login, verify, status_write...)")
	errorCode := fs.String("error-code", "", "yalnızca error_code")
	level := fs.String("level", "", "yalnızca log seviyesi (INFO, WARN, ERROR, DEBUG)")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}

	target := strings.TrimSpace(*filePath)
	if target == "" {
		target = filepath.Join(paths.LogDir, logx.LogFileName)
	}

	report, err := logx.AnalyzeFile(target, *maxBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if strings.TrimSpace(*filePath) != "" {
				fmt.Fprintf(stderr, "dosya bulunamadı: %s\n", target)
				return exitError
			}
			if *asJSON {
				if err := writeJSON(stdout, logx.Analysis{Levels: map[string]int{}, Components: map[string]int{}, Phases: map[string]int{}, ErrorCodes: map[string]int{}, Reasons: map[string]int{}, States: map[string]int{}, Messages: map[string]int{}}); err != nil {
					fmt.Fprintln(stderr, err)
					return exitError
				}
			} else {
				fmt.Fprintf(stdout, "log_file: %s\n\n", target)
				fmt.Fprintln(stdout, "(henüz log dosyası yok)")
				fmt.Fprintln(stdout, "İpucu: `gsbwifi-alive run`, `once`, `check` veya `settings set` log oluşturur; `settings` ile ayarları kontrol edebilirsin.")
			}
			return exitOK
		}
		fmt.Fprintln(stderr, err)
		return exitError
	}

	report.Findings = filterFindings(report.Findings, *component, *phase, *errorCode, *level)
	report.RecentErrors = filterRecent(report.RecentErrors, *component, *phase, *errorCode, *level)
	if *recent > 0 {
		if len(report.Findings) > *recent {
			report.Findings = report.Findings[len(report.Findings)-*recent:]
		}
		if len(report.RecentErrors) > *recent {
			report.RecentErrors = report.RecentErrors[len(report.RecentErrors)-*recent:]
		}
	}

	if *asJSON {
		if err := writeJSON(stdout, report); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
	} else {
		fmt.Fprintf(stdout, "log_file: %s\n\n", target)
		fmt.Fprint(stdout, logx.RenderAnalysis(report))
	}
	return exitOK
}

func filterFindings(in []logx.Finding, component, phase, errorCode, level string) []logx.Finding {
	if component == "" && phase == "" && errorCode == "" && level == "" {
		return in
	}
	var out []logx.Finding
	for _, finding := range in {
		if component != "" && !strings.EqualFold(finding.Component, component) {
			continue
		}
		if phase != "" && !strings.EqualFold(finding.Phase, phase) {
			continue
		}
		if errorCode != "" && !strings.EqualFold(finding.ErrorCode, errorCode) {
			continue
		}
		if level != "" && !strings.EqualFold(finding.Level, strings.ToUpper(level)) {
			continue
		}
		out = append(out, finding)
	}
	return out
}

func filterRecent(in []logx.LogRecord, component, phase, errorCode, level string) []logx.LogRecord {
	if component == "" && phase == "" && errorCode == "" && level == "" {
		return in
	}
	var out []logx.LogRecord
	for _, rec := range in {
		if component != "" && !strings.EqualFold(rec.Component, component) {
			continue
		}
		if phase != "" && !strings.EqualFold(rec.Phase, phase) {
			continue
		}
		if errorCode != "" && !strings.EqualFold(rec.ErrorCode, errorCode) {
			continue
		}
		if level != "" && !strings.EqualFold(rec.Level, strings.ToUpper(level)) {
			continue
		}
		out = append(out, rec)
	}
	return out
}
