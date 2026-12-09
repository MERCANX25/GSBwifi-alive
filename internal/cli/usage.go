package cli

import (
	"fmt"
	"io"
)

// flagHelp describes one command flag for the help screen. Flags are rendered
// with a double dash even though the flag package accepts a single dash.
type flagHelp struct {
	Name        string
	Value       string
	Description string
}

// commandHelp is the single help table for every command. Keeping summary,
// flags, and examples here makes `gsbwifi-alive help <komut>` and
// `gsbwifi-alive <komut> --help` print exactly the same text.
type commandHelp struct {
	Summary  string
	Flags    []flagHelp
	Examples []string
}

var commandHelps = map[string]commandHelp{
	"run": {
		Summary: "Oturumu sürekli açık tut (Ctrl+C ile durur)",
		Flags: []flagHelp{
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
			{Name: "log-level", Value: "seviye", Description: "debug | info | warn | error"},
		},
		Examples: []string{
			"gsbwifi-alive run",
			"gsbwifi-alive run --log-level debug",
		},
	},
	"once": {
		Summary: "Tek kontrol yap ve çık",
		Flags: []flagHelp{
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
			{Name: "log-level", Value: "seviye", Description: "debug | info | warn | error"},
			{Name: "json", Description: "Durumu JSON olarak yazdır"},
		},
		Examples: []string{
			"gsbwifi-alive once",
			"gsbwifi-alive once --json",
		},
	},
	"status": {
		Summary: "Son durumu göster (ağ isteği atmaz)",
		Flags: []flagHelp{
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
			{Name: "json", Description: "Durumu JSON olarak yazdır"},
		},
		Examples: []string{
			"gsbwifi-alive status",
			"gsbwifi-alive status --json",
		},
	},
	"logout": {
		Summary: "Portaldan çıkış yap (test)",
		Flags: []flagHelp{
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
			{Name: "log-level", Value: "seviye", Description: "debug | info | warn | error"},
		},
		Examples: []string{"gsbwifi-alive logout"},
	},
	"check": {
		Summary: "Canlı teşhis yap",
		Flags: []flagHelp{
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
			{Name: "log-level", Value: "seviye", Description: "debug | info | warn | error"},
			{Name: "json", Description: "Raporu JSON olarak yazdır"},
			{Name: "test-login", Description: "Gerçek portal girişi dene"},
			{Name: "test-logout", Description: "Gerçek portal çıkışı dene"},
		},
		Examples: []string{
			"gsbwifi-alive check",
			"gsbwifi-alive check --test-login",
		},
	},
	"paths": {
		Summary: "Platform standardı yolları göster",
		Flags: []flagHelp{
			{Name: "json", Description: "Yolları JSON olarak yazdır"},
		},
		Examples: []string{
			"gsbwifi-alive paths",
			"gsbwifi-alive paths --json",
		},
	},
	"logs": {
		Summary: "Son logları göster veya anonim destek paketi üret",
		Flags: []flagHelp{
			{Name: "tail", Value: "N", Description: "Son N log satırını göster (varsayılan 20)"},
			{Name: "export", Description: "Anonim destek paketi (.zip) üret"},
			{Name: "redact-level", Value: "seviye", Description: "standard veya strict"},
			{Name: "out", Value: "dosya", Description: "--export çıktı dosyası"},
			{Name: "yes", Description: "Export onay sorusunu atla"},
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
		},
		Examples: []string{
			"gsbwifi-alive logs --tail 50",
			"gsbwifi-alive logs --export --out destek.zip",
		},
	},
	"logs inspect": {
		Summary: "Log teşhisi: problem yeri, sık hata ve öneri",
		Flags: []flagHelp{
			{Name: "file", Value: "dosya", Description: "Tek bir log dosyası veya rotated aktif log yolu"},
			{Name: "json", Description: "Makine okunur JSON raporu"},
			{Name: "recent", Value: "N", Description: "Gösterilecek son sorun sayısı (varsayılan 50)"},
			{Name: "max-bytes", Value: "N", Description: "Okunacak en fazla byte"},
			{Name: "component", Value: "ad", Description: "Yalnızca component (run, check, once...)"},
			{Name: "phase", Value: "ad", Description: "Yalnızca phase (portal_check, login, verify...)"},
			{Name: "error-code", Value: "kod", Description: "Yalnızca error_code"},
			{Name: "level", Value: "seviye", Description: "Yalnızca log seviyesi (INFO, WARN, ERROR, DEBUG)"},
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
		},
		Examples: []string{
			"gsbwifi-alive logs inspect",
			"gsbwifi-alive logs inspect --error-code invalid_credentials",
		},
	},
	"settings set": {
		Summary: "TC Kimlik No ve şifreyi config_dir/.env dosyasına kaydet",
		Flags: []flagHelp{
			{Name: "tc", Value: "11-hane", Description: "T.C. Kimlik No"},
			{Name: "password", Value: "sifre", Description: "GSBWIFI şifresi"},
			{Name: "password-stdin", Description: "Şifreyi stdin'den tek satır olarak oku"},
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
		},
		Examples: []string{
			"gsbwifi-alive settings set",
			"gsbwifi-alive settings set --tc <11-haneli-tc> --password-stdin",
		},
	},
	"config show": {
		Summary: "Yapılandırma durumunu göster (sırlar maskelenir)",
		Flags: []flagHelp{
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
		},
		Examples: []string{
			"gsbwifi-alive settings show",
			"gsbwifi-alive config show --config /özel/config.yaml",
		},
	},
	"config init": {
		Summary: "config.yaml şablonunu config dizinine oluştur",
		Flags: []flagHelp{
			{Name: "force", Description: "Var olan config.yaml üzerine yaz"},
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
		},
		Examples: []string{
			"gsbwifi-alive settings init",
			"gsbwifi-alive settings init --force",
		},
	},
	"config path": {
		Summary: "config.yaml, .env ve config dizini yollarını göster",
		Flags: []flagHelp{
			{Name: "config", Value: "dosya", Description: "config.yaml yolu (veya GSBWIFI_CONFIG)"},
		},
		Examples: []string{"gsbwifi-alive settings path"},
	},
}

// printCommandHelp writes the shared help text for name. It reports whether the
// command exists.
func printCommandHelp(w io.Writer, name string) bool {
	help, ok := commandHelps[name]
	if !ok {
		return false
	}
	fmt.Fprintf(w, "gsbwifi-alive %s - %s\n\n", name, help.Summary)
	fmt.Fprintln(w, "kullanım:")
	fmt.Fprintf(w, "  gsbwifi-alive %s [seçenekler]\n", name)
	if len(help.Flags) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "seçenekler:")
		for _, f := range help.Flags {
			left := "--" + f.Name
			if f.Value != "" {
				left += " <" + f.Value + ">"
			}
			fmt.Fprintf(w, "  %-24s %s\n", left, f.Description)
		}
	}
	if len(help.Examples) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "örnekler:")
		for _, example := range help.Examples {
			fmt.Fprintf(w, "  %s\n", example)
		}
	}
	return true
}

// cmdHelp prints either the command list or one command's help.
func cmdHelp(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return exitOK
	}
	if !printCommandHelp(stdout, args[0]) {
		fmt.Fprintf(stderr, "bilinmeyen komut: %s\nTüm komutlar için: gsbwifi-alive help\n", args[0])
		return exitError
	}
	return exitOK
}

// suggestCommand returns a near match for an unknown command, or "".
func suggestCommand(input string) string {
	commands := []string{
		"run", "once", "status", "logout", "check", "paths",
		"logs", "config", "settings", "version", "help",
	}
	lower := input
	for _, command := range commands {
		if len(lower) >= 3 && (len(command) >= len(lower) && command[:len(lower)] == lower) {
			return command
		}
	}
	return ""
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `gsbwifi-alive %s - GSBWIFI captive portal oturum koruyucu

Kullanım:
  gsbwifi-alive <komut> [seçenekler]

Komutlar:
  run        Arka planda sürekli çalış (önerilen: systemd user service)
  once       Tek kontrol yap ve çık
  status     Son durumu göster (--json: wifiSentinel/NerveDispatch sözleşmesi)
  logout     Portaldan çıkış yap (test)
  check      Canlı teşhis (--test-login, --test-logout, --json)
  paths      Platform standardı yolları göster (--json)
  logs       Son logları göster; inspect ile teşhis; --export ile anonim destek paketi üret
  config     Kimlik bilgisi ve ayarları yönet (set, show, init, path)
  settings   config için kısa kullanıcı komutu; argümansız show
  version    Sürümü yazdır
  help       Bu metni göster; help <komut> ile komut yardımı

Seçenekler (ilgili komutlarda):
  --config <dosya>      config.yaml yolu (veya GSBWIFI_CONFIG)
  --log-level <seviye>  debug | info | warn | error (run/once/check/logout)
  --verbose, -v         Konsola da tam log bas (--log-level debug bunu açar)
  --json                Makine okunabilir JSON çıktı (status/check/paths/once)
  logs --tail N         Son N log satırını göster (varsayılan 20)
  logs inspect          Log teşhisi: problem lokalizasyonu + sık hata + öneri
  logs inspect --file   Arkadaştan gelen log dosyasını analiz et
  logs inspect --json   Makine okunur log analizi
  logs inspect filters  --component, --phase, --error-code, --level, --recent
  logs --export         Anonim destek paketi (.zip) üret
  logs --redact-level   standard | strict
  logs --out <dosya>    Export çıktı yolu
  logs --yes            Export onay sorusunu atla

Eski Python bayrakları (alias): --daemon/-d, --once/-o, --status/-s,
--logout/-l, --config/-c, --version/-V

Örnekler:
  gsbwifi-alive settings set            # TC/şifreyi sorar ve kaydeder
  gsbwifi-alive settings                # ayar durumunu gösterir (maskeli)
  gsbwifi-alive once
  gsbwifi-alive run --config ~/.config/gsbwifi-alive/config.yaml
  gsbwifi-alive status --json
  gsbwifi-alive check --test-login
  gsbwifi-alive logs inspect --file gsbwifi-alive.log
  gsbwifi-alive logs inspect --error-code invalid_credentials
  gsbwifi-alive logs inspect --component daemon --phase login
  gsbwifi-alive logs --export --redact-level standard

Kimlik bilgileri yalnızca config_dir/.env dosyasından veya GSBWIFI_*
ortam değişkenlerinden okunur; çalışma dizinindeki .env yok sayılır.
`, version)
}
