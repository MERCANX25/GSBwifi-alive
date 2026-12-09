package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
)

// cmdRunFunc lets tests replace the foreground run command.
var cmdRunFunc = cmdRun

// cmdInteractiveLaunch is the double-click / no-argument flow: set up missing
// credentials, then keep the session alive in the foreground.
func cmdInteractiveLaunch(stdout, stderr io.Writer) int {
	fmt.Fprintln(stdout, "gsbwifi-alive "+version)
	fmt.Fprintln(stdout)

	paths, err := resolvePaths("")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}

	needsSetup, ok := interactiveNeedsSetup(stderr)
	if !ok {
		return exitError
	}
	if needsSetup {
		fmt.Fprintln(stdout, "İlk kurulum: TC Kimlik No ve şifre gerekli.")
		fmt.Fprintf(stdout, "Ayar dosyası: %s\n\n", paths.EnvFile)
		if code := cmdConfig([]string{"set"}, stdout, stderr); code != exitOK {
			return code
		}
		fmt.Fprintln(stdout)
	}

	fmt.Fprintln(stdout, "gsbwifi-alive çalışıyor: GSBWIFI oturumunuz açık tutulacak.")
	fmt.Fprintln(stdout, "Bu pencere açık kaldığı sürece koruma devam eder. Durdurmak için pencereyi kapatın veya Ctrl+C.")
	fmt.Fprintln(stdout, "Arka planda sürekli çalıştırmak için README'deki \"Servis olarak çalıştırma\" bölümüne bakın.")
	fmt.Fprintln(stdout)
	return cmdRunFunc(nil, stdout, stderr)
}

// interactiveNeedsSetup reports whether credentials are missing. ok is false
// when the configuration is broken for another reason and the error has been
// printed.
func interactiveNeedsSetup(stderr io.Writer) (needsSetup bool, ok bool) {
	cfg, loadErr := config.Load(config.LoadOptions{})
	if loadErr == nil {
		if validateErr := cfg.Validate(); validateErr == nil {
			return false, true
		} else if missingCredentials(validateErr) {
			return true, true
		} else {
			fmt.Fprintln(stderr, validateErr)
			printCredentialHint(stderr, "")
			return false, false
		}
	}
	if missingCredentials(loadErr) {
		return true, true
	}
	fmt.Fprintln(stderr, loadErr)
	return false, false
}

func missingCredentials(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "GSBWIFI_TC_KIMLIK") || strings.Contains(msg, "GSBWIFI_SIFRE")
}

func printCredentialHint(w io.Writer, configPath string) {
	fmt.Fprintln(w, "Sonraki adımlar:")
	fmt.Fprintln(w, "  • Hızlı kurulum:   gsbwifi-alive settings set")
	fmt.Fprintln(w, "  • Ayar şablonu:   gsbwifi-alive settings init")
	fmt.Fprintln(w, "  • Durumu kontrol: gsbwifi-alive settings show")
	fmt.Fprintln(w, "  • Dosya konumu:   gsbwifi-alive settings path")
	fmt.Fprintln(w, "  • Otomatik akış:  terminalde gsbwifi-alive run / once")
	fmt.Fprintln(w, "  • Geçici kullanım: GSBWIFI_TC_KIMLIK=... GSBWIFI_SIFRE=... gsbwifi-alive once")
	if configPath != "" {
		fmt.Fprintf(w, "  • Özel config:    gsbwifi-alive settings set --config %s\n", configPath)
	}
}

func isInteractiveTerminal() bool {
	return stdinIsTerminal() && stdoutIsTerminal()
}

func stdoutIsTerminal() bool {
	file, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (file.Mode() & os.ModeCharDevice) != 0
}
