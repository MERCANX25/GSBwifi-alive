package cli

import (
	"fmt"
	"io"
)

func cmdConfig(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printConfigUsage(stderr)
		return exitError
	}
	switch args[0] {
	case "set":
		return cmdConfigSetCredentials(args[1:], stdout, stderr)
	case "init":
		return cmdConfigInit(args[1:], stdout, stderr)
	case "show":
		return cmdConfigShow(args[1:], stdout, stderr)
	case "path":
		return cmdConfigPath(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		printConfigUsage(stdout)
		return exitOK
	default:
		fmt.Fprintf(stderr, "bilinmeyen config alt komutu: %s\n\n", args[0])
		printConfigUsage(stderr)
		return exitError
	}
}

func printConfigUsage(w io.Writer) {
	fmt.Fprintln(w, `Kullanım:
  gsbwifi-alive config <alt-komut> [seçenekler]
  gsbwifi-alive settings <alt-komut> [seçenekler]   # kısa takma ad

Alt komutlar:
  init   config.yaml şablonunu config dizinine oluşturur (düzenlenebilir)
  set    TC Kimlik No ve şifreyi config_dir/.env dosyasına kaydeder
  show   Yapılandırma durumunu gösterir (sırlar maskelenir)
  path   config.yaml, .env ve config dizini yollarını gösterir
  help   Bu metni gösterir

Hızlı senaryolar:
  gsbwifi-alive settings                 # ayarları gör
  gsbwifi-alive settings set             # TC/şifreyi sorar ve kaydeder
  gsbwifi-alive settings set --tc <11-haneli-tc> --password 'sifre'
  gsbwifi-alive settings set --tc-kimlik <11-haneli-tc> --sifre 'sifre'
  printf 'sifre\n' | gsbwifi-alive settings set --tc <11-haneli-tc> --password-stdin
  gsbwifi-alive settings init            # config.yaml oluştur
  gsbwifi-alive settings init --force    # mevcut config.yaml üzerine yaz
  gsbwifi-alive settings show
  gsbwifi-alive settings path
  gsbwifi-alive settings set --config /özel/yol/config.yaml

Daha sonra:
  gsbwifi-alive once
  gsbwifi-alive run
  gsbwifi-alive check --test-login
  gsbwifi-alive logs

Kimlik önceliği:
  GSBWIFI_TC_KIMLIK / GSBWIFI_SIFRE ortam değişkenleri
  config_dir/.env
  config.yaml sadece kimlik dışı ayarlar içindir

Not:
  Kimlik bilgileri yalnızca config dizinindeki .env dosyasına yazılır.
  Çalışma dizinindeki .env asla okunmaz/yazılmaz.
  Diğer ayarlar (check_interval, log_level, target_ssid, portal...) config.yaml içindedir.`)
}
