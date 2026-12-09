package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
)

// outsideDir reports whether file lives outside dir. An empty dir cannot be
// verified, so it counts as outside. The pure path comparison is testable on
// any platform.
func outsideDir(file, dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return true
	}
	rel, err := filepath.Rel(dir, file)
	if err != nil {
		return true
	}
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// warnWindowsConfigACL prints one line when a custom config path puts secrets
// outside the per-user %APPDATA% directory on Windows. It never changes
// permissions itself.
func warnWindowsConfigACL(w io.Writer, paths config.Paths) {
	if runtime.GOOS != "windows" {
		return
	}
	appData := strings.TrimSpace(os.Getenv("APPDATA"))
	if appData == "" {
		return
	}
	defaultDir := filepath.Join(appData, "gsbwifi-alive")
	if !outsideDir(paths.EnvFile, defaultDir) {
		return
	}
	fmt.Fprintf(w, "uyarı: .env dosyası %%APPDATA%% dışında (%s); başka kullanıcılar okuyabilir.\n", paths.EnvFile)
	fmt.Fprintf(w, "İzinleri kısıtlamak için: icacls \"%s\" /inheritance:r /grant:r \"%%USERNAME%%:R,W\"\n", paths.EnvFile)
}
