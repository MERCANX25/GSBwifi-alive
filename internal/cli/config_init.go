package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/Mefamex/GSBwifi-alive/internal/fsutil"
)

func cmdConfigInit(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("config init", stderr)
	configPath := addConfigFlag(fs)
	force := fs.Bool("force", false, "var olan config.yaml üzerine yaz")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	if err := os.MkdirAll(paths.ConfigDir, 0o700); err != nil {
		fmt.Fprintf(stderr, "config dizini oluşturulamadı: %v\n", err)
		return exitError
	}
	if !*force {
		if _, err := os.Stat(paths.ConfigFile); err == nil {
			fmt.Fprintf(stdout, "zaten var: %s\n", paths.ConfigFile)
			fmt.Fprintln(stdout, "üzerine yazmak için: gsbwifi-alive settings init --force")
			return exitOK
		}
	}
	content := defaultConfigYAML()
	if err := fsutil.WriteFileAtomic(paths.ConfigFile, []byte(content), 0o600); err != nil {
		fmt.Fprintf(stderr, "config.yaml yazılamadı: %v\n", err)
		return exitError
	}
	fmt.Fprintf(stdout, "oluşturuldu: %s\n", paths.ConfigFile)
	fmt.Fprintln(stdout, "düzenleyip kaydedin; sonra: gsbwifi-alive settings show")
	return exitOK
}

func defaultConfigYAML() string {
	return `# gsbwifi-alive yapılandırması
# Bu dosyayı düzenleyerek ayarları değiştirebilirsiniz.
# Öncelik: GSBWIFI_* ortam değişkenleri > config_dir/.env > bu dosya > varsayılanlar.
#
# Kimlik bilgileri (TC/şifre) burada DEĞİL, .env dosyasındadır:
#   gsbwifi-alive config set

# Kontrol aralığı (saniye). En az 5. Varsayılan: 60
check_interval: 60

# Log seviyesi: debug | info | warn | error (varsayılan: info)
# debug: sorun giderme (kaynak satırı ekler)
log_level: info

# İsteğe bağlı SSID filtresi. Boş bırakılırsa SSID filtresi uygulanmaz.
# GSBWIFI dışındaki ağlarda giriş denenmesini istemiyorsanız "GSBWIFI" yazın.
target_ssid: ""

portal:
  # Giriş yalnızca HTTPS üzerinden yapılır; TLS doğrulaması kapatılamaz.
  login_url: "https://wifi.gsb.gov.tr/j_spring_security_check"
  logout_url: "https://wifi.gsb.gov.tr/logout"
  test_url: "http://connectivitycheck.gstatic.com/generate_204"
  username_field: "j_username"
  password_field: "j_password"
  success_text: "giriş başarılı"
`
}
