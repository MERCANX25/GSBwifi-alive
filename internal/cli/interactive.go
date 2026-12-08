package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
)

func cmdInteractiveLaunch(stdout, stderr io.Writer) int {
	fmt.Fprintln(stdout, "gsbwifi-alive "+version)
	fmt.Fprintln(stdout)

	paths, err := resolvePaths("")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	cfg, loadErr := config.Load(config.LoadOptions{})
	if loadErr == nil {
		if err := cfg.Validate(); err == nil {
			fmt.Fprintf(stdout, "Ayarlar hazır: %s\n", paths.EnvFile)
			fmt.Fprintln(stdout, "Tek kontrol çalıştırılıyor... (sürekli çalışma için: gsbwifi-alive run)")
			fmt.Fprintln(stdout)
			return cmdOnce(nil, stdout, stderr)
		}
		if missingCredentials(loadErr) || missingCredentials(cfg.Validate()) {
			fmt.Fprintln(stdout, "İlk kurulum: TC Kimlik No ve şifre gerekli.")
			fmt.Fprintf(stdout, "Ayar dosyası: %s\n\n", paths.EnvFile)
			if code := cmdConfig([]string{"set"}, stdout, stderr); code != exitOK {
				return code
			}
			fmt.Fprintln(stdout)
			fmt.Fprintln(stdout, "Kurulum tamam. Tek kontrol çalıştırılıyor...")
			fmt.Fprintln(stdout, "Sürekli çalışma için: gsbwifi-alive run")
			fmt.Fprintln(stdout)
			return cmdOnce(nil, stdout, stderr)
		}
		fmt.Fprintln(stderr, loadErr)
		printCredentialHint(stderr, "")
		return exitError
	}

	// Config exists but couldn't be loaded (parse error etc.) - show it.
	fmt.Fprintln(stderr, loadErr)
	return exitError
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
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}
