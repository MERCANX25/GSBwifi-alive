package cli

import (
	"fmt"
	"io"
)

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `gsbwifi-alive %s — GSBWIFI captive portal oturum koruyucu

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
  help       Bu metni göster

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
