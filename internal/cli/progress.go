package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
)

// newRunProgress returns human-readable cycle printers for a foreground run.
// When stdout is not a terminal (systemd, CI) nothing is printed because the
// journal already receives the file log.
func newRunProgress(stdout io.Writer) (onCycle func(plugin.Status), onLoginStart func()) {
	if !stdoutIsTerminal() {
		return nil, nil
	}
	onCycle = func(status plugin.Status) {
		fmt.Fprintf(stdout, "%s  %s\n", time.Now().Format("15:04:05"), cycleSummary(status))
	}
	onLoginStart = func() {
		fmt.Fprintf(stdout, "%s  portal bulundu, giriş yapılıyor...\n", time.Now().Format("15:04:05"))
	}
	return onCycle, onLoginStart
}

func cycleSummary(status plugin.Status) string {
	switch status.State {
	case plugin.StateConnected:
		return "bağlı  (internet var)"
	case plugin.StateLoginInProgress:
		return "portal bulundu, giriş yapılıyor..."
	case plugin.StateLoginFailed:
		if status.LastError == "invalid_credentials" {
			return "giriş başarısız: şifre ya da TC yanlış (düzeltmek için: gsbwifi-alive settings set)"
		}
		return "giriş başarısız (" + orDash(status.LastError) + ")"
	case plugin.StateCaptchaRequired:
		return "doğrulama gerekli; tarayıcıdan giriş yapın"
	default:
		return "bağlantı yok; yeniden denenecek"
	}
}
