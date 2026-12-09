# GSBwifi-alive

**[English](./README.md)** · **Türkçe**

|              |                                                                                 |
| ------------ | ------------------------------------------------------------------------------- |
| **Yazar**    | [Mefamex](https://github.com/Mefamex)                                           |
| **Web**      | [https://www.mefamex.com/](https://www.mefamex.com/)                            |
| **Lisans**   | MIT                                                                             |
| **Oluşturma** | 2026-12-08                                                                     |
| **Güncelleme** | 2026-12-09                                                                    |
| **Teknoloji** | Go 1.24, `gopkg.in/yaml.v3`, `golang.org/x/term`, `CGO_ENABLED=0`            |
| **Platform** | Linux, macOS, Windows                                                           |
| **Durum**    | Aktif Geliştirme                                                                |
| **Şablon**   | [mfmx-project-conventions](https://github.com/Mefamex/mfmx-project-conventions) |

GSBWIFI captive portal otomatik giriş ve oturum canlı tutma. Bağlantı kontrol edilir, portala HTTPS ile giriş yapılır, oturum doğrulanır ve yerel JSON durum üretilir. Tek statik binary terminal, `wifiSentinel` ve `NerveDispatch` kullanıcılarına hizmet eder; ek çalışma zamanı ya da `sudo` gerekmez.

> **Oturum başlangıcı (geliştirici veya AI ajan):** Çalışma belgeleri [`docs/`](./docs/) altındadır. Önce [`docs/TODO.md`](./docs/TODO.md), [`docs/NOTES.md`](./docs/NOTES.md), [`docs/STRUCTURE.md`](./docs/STRUCTURE.md) okunur. Kurallar bağlantılı şablon deposundadır; zorunlu özel not yoktur.

## 1. Mimari ve Akış

```text
[connectivity probe] -> 204 ok / 302 to portal host -> [HTTPS login] -> [verify] -> state.json -> status --json -> wifiSentinel / NerveDispatch
```

Her döngü yapılandırılmış bağlantı ucunu kontrol eder. Portal host'una uyan yönlendirme girişi başlatır, kısa tekrar kontrolü oturumu doğrular, sonuç atomik yazılır. İsteğe bağlı `target_ssid` filtresi portal işlemini daraltır; temel tespit için gerekmez. Bağlantı yokken kontrol 10 sn'de bir yapılır. Kimlik reddedilirse otomatik giriş durur; kimlik değişince ya da süreç yeniden başlayınca tekrar dener. CAPTCHA ve OTP bildirilir, çözülmez.

**Entegrasyon.** [`plugin.yaml`](./plugin.yaml); NerveDispatch için `status_cmd`, `paths_cmd`, `login-now`, `logout`, `export-logs` sağlar. `wifiSentinel`, `WIFISENTINEL_PORTAL_HELPER_STATUS_CMD` ile `gsbwifi-alive status --json` çağırabilir. `login_in_progress`, `portal_login_needed` portal girişi bekliyor; `captcha_required`, `login_failed`, `invalid_credentials`, `stale` dikkat ister. `invalid_credentials`, `gsbwifi-alive settings set` komutunu gösterir.

## 2. Temel Yetenekler

- **Sürekli koruma:** `run`, `once`, `check`, `logout`, `status`, `settings`, `paths`, `logs`, argümansız etkileşimli başlatma.
- **Güvenli giriş:** Yalnızca HTTPS, sertifika doğrulama, yönlendirme takibi yok, proxy alınmaz, kimlik yalnızca yapılandırılmış portal host'una gider.
- **Güvenli hata yönetimi:** Kimlik reddinde otomatik deneme durur; CAPTCHA geri çekilir; hata kodları sınıflandırılır; portal gövdesi basılmaz; tek süreç kilidi durumu korur.
- **Güncel durum:** `status`, `status --json`, `schema_version: 1`, `state`, `last_check_at`, `last_error`, `details`, `running`, `stale`, `internet_online`, `last_login_at`, PID kontrolü. Çalışmayan sürecin eski durumu `disconnected`, `stale` olur; portal hatası gibi okunmaz.
- **Taşınabilir çıktı:** Türkçe kullanıcı mesajları, sakin konsol, `-v`, `--verbose`, `--log-level debug`, dönen dosya logu, `logs inspect`, anonim `logs --export`.
- **Çift tıklama:** Windows `.cmd`, macOS `.command`, Linux `.desktop`, shell başlatıcıları; eksik kimlik sorulur, ön plan koruması başlar, ilerleme basılır, gerekirse Enter beklenir.

## 3. Teknoloji Yığını ve Gereksinimler

- Release binary kullanıcıya Go, ek çalışma zamanı, yönetici hakkı veya ek paket istemez. `CGO_ENABLED=0`; Linux, macOS, Windows; AMD64, ARM64.
- Kaynaktan derleme Go 1.24+. `Makefile`, `.goreleaser.yaml`, `scripts/build.sh`. Release arşivinde `scripts/build.sh` gerekmez.
- Etkileşimli kurulum için terminal. Etkileşimsiz çalıştırma için `GSBWIFI_TC_KIMLIK`, `GSBWIFI_SIFRE` ya da önceden kayıtlı kimlik; şifre `--password-stdin` ile verilebilir.
- SSID okuma için Windows 11 (24H2+), macOS 14+, macOS 15+ konum izni istenebilir. Temel portal tespiti SSID istemez. Portal Wi-Fi rastgele MAC özelliğini kapatın. `sudo` kullanılmaz.

## 4. Kurulum ve Hızlı Başlangıç

### Windows

1. Windows `.zip` indirin, açın, `gsbwifi-alive.cmd` dosyasına çift tıklayın (veya `gsbwifi-alive.exe`). T.C. Kimlik No girin; şifre gizli sorulur ve tekrar istenir. Pencereyi açık tutun.
2. Terminal: `.\gsbwifi-alive.exe` ya da `.\gsbwifi-alive.exe run`.
3. Ctrl+C veya pencereyi kapatarak durdurun; Explorer başlatması kapanmadan önce Enter bekleyebilir.
4. İmzasız binary SmartScreen açabilir; "Daha fazla bilgi" -> "Yine de çalıştır"; kurumsal kullanımda kod imzalama.

### macOS

1. macOS `.tar.gz` indirin, açın, `chmod +x gsbwifi-alive`, `gsbwifi-alive.command` dosyasına çift tıklayın. T.C. Kimlik No girin; şifre gizli sorulur ve tekrar istenir. Terminal penceresini açık tutun.
2. Terminal: `./gsbwifi-alive` ya da `./gsbwifi-alive run`; Ctrl+C durdurur.
3. `chmod +x gsbwifi-alive.command`; imzasız binary için `xattr -d com.apple.quarantine gsbwifi-alive`.
4. `gsbwifi-alive.command` binary ile aynı klasörde; release arşivleri böyle gelir.

### Linux

1. Linux `.tar.gz` indirin, binary ve başlatıcıları açın, `chmod +x gsbwifi-alive gsbwifi-alive-launcher.sh`. `gsbwifi-alive.desktop` çift tıklayın ya da `./gsbwifi-alive-launcher.sh`. T.C. Kimlik No girin; şifre gizli sorulur ve tekrar istenir. Terminali açık tutun.
2. Terminal: `./gsbwifi-alive` ya da `./gsbwifi-alive run`; Ctrl+C durdurur.
3. `.desktop`, `Exec` yolu kendi klasörünü kullanır; taşırsanız `Exec` düzeltin. Dosya yöneticisi güven sorabilir.
4. `.desktop` ve shell sonunda Enter bekler; `run` koruması etkilenmez.

**Kaynaktan derleme:** `git clone https://github.com/Mefamex/GSBwifi-alive.git`, `cd GSBwifi-alive`, `make build`, `make test`. Windows `make` olmadan `go build ./cmd/gsbwifi-alive`. `make snapshot`, GoReleaser kuruluysa yerel paket üretir.

## 5. Yapılandırma

`gsbwifi-alive settings set`, `GSBWIFI_TC_KIMLIK`, `GSBWIFI_SIFRE` değerlerini `config_dir/.env` dosyasına yazar; `0600`; diğer satırlar korunur. `settings`, `settings show` maskeli gösterir; `settings init` `config.yaml` oluşturur; `settings path` yolları gösterir. `config` takma adıdır. `.env` yalnızca config dizininden okunur; çalışma dizinindeki `.env` okunmaz. `GSBWIFI_*` ortam değişkenleri > `.env` > `config.yaml` > varsayılan.

| Platform | Config dizini | State dizini | Log dizini |
| :--- | :--- | :--- | :--- |
| Linux | `~/.config/gsbwifi-alive` | `~/.local/state/gsbwifi-alive` | `<state>/logs` |
| macOS | `~/Library/Application Support/gsbwifi-alive` | `~/Library/Application Support/gsbwifi-alive` | `~/Library/Logs/gsbwifi-alive` |
| Windows | `%APPDATA%\gsbwifi-alive` | `%LOCALAPPDATA%\gsbwifi-alive` | `%LOCALAPPDATA%\gsbwifi-alive\logs` |

`GSBWIFI_CONFIG` veya `--config` başka `config.yaml` seçer; `.env` onun klasöründedir. `gsbwifi-alive paths`. Linux `XDG_CONFIG_HOME`, `XDG_STATE_HOME`. Windows `.env` yalnızca sizin hesabınıza açık olsun (`icacls ... /inheritance:r /grant:r "%USERNAME%:R,W"`); doğrulanamazsa uyarı basılır.

```yaml
target_ssid: ""            # boş = SSID filtresi yok
check_interval: 60         # saniye, en az 5
log_level: info
portal:
  login_url: "https://wifi.gsb.gov.tr/j_spring_security_check"
  logout_url: "https://wifi.gsb.gov.tr/logout"
  test_url: "http://connectivitycheck.gstatic.com/generate_204"
  username_field: "j_username"
  password_field: "j_password"
  success_text: "giriş başarılı"
```

Etkileşimli `settings set` veya `--password-stdin` tercih edin. `--password`, komut geçmişine ve `ps` çıktısına düşer; yardımda son sıradadır. `--password 'sifre'` yerine `--password-stdin` ya da etkileşimli giriş kullanın. Örnek: `--tc <11-haneli-tc> --password-stdin`. Bayraklar `gsbwifi-alive settings set --help`. `GSBWIFI_TARGET_SSID`, `GSBWIFI_CHECK_INTERVAL`, `GSBWIFI_LOGIN_URL`, `GSBWIFI_LOGOUT_URL`, `GSBWIFI_TEST_URL`, `GSBWIFI_USERNAME_FIELD`, `GSBWIFI_PASSWORD_FIELD`, `GSBWIFI_SUCCESS_TEXT`, `GSBWIFI_LOG_LEVEL`, `GSBWIFI_TC_KIMLIK`, `GSBWIFI_SIFRE`. `config.ini`, `--speed`, `--full-cycle` desteklenmez.

## 6. Kullanım ve Komutlar

```bash
gsbwifi-alive                         # kurulum, sonra sürekli koruma
gsbwifi-alive run                     # ön plan
gsbwifi-alive once                    # tek kontrol; --json
gsbwifi-alive check                   # teşhis; --test-login; --test-logout; --json
gsbwifi-alive status                  # insan çıktısı; --json
gsbwifi-alive paths                   # --json
gsbwifi-alive settings set            # gizli şifre, iki kez
gsbwifi-alive logs --tail 100         # son loglar
gsbwifi-alive logs inspect            # bulgu ve öneri
gsbwifi-alive logs --export --yes     # anonim destek paketi
gsbwifi-alive logout                  # portal çıkış testi
gsbwifi-alive version
```

Global `-v`, `--verbose`; komut `--log-level`, `-c`, `--config`, `--help`. `login-now`, `once`. `logs --export`: `--out`, `--redact-level standard|strict`, `--yes`; etkileşimsiz `--yes`. Alan haritası [`docs/LOGGING.md`](./docs/LOGGING.md).

**Çıkış kodları.** `0`; `1`; `2` `login_failed`, `captcha_required`; `3`. `once` kimlik reddi ve CAPTCHA `2`, bağlı değil `3`. `settings show` eksik kimlikte başarısız değildir.

**`status --json`.** `state`: `connected`, `portal_login_needed`, `login_in_progress`, `captcha_required`, `login_failed`, `disconnected`. `last_error`: `""`, `tls_error`, `timeout`, `cross_host_redirect`, `invalid_credentials`, `captcha_required`, `http_error`, `network_error`. `details.stale`, `internet_online`, `current_ssid`, `target_ssid`, `last_login_at`, `pid`, `os`, `arch`, `on_target_network`. Bayat çıktıda alanlar kalır; silme/yeniden adlandırma yok. Bayat insan çıktısı `gsbwifi-alive run`. Ayrıntı [`docs/STRUCTURE.md`](./docs/STRUCTURE.md), `plugin.yaml`.

### Servis olarak çalıştırma

Linux `systemd --user`, `ExecStart=%h/.local/bin/gsbwifi-alive run`, `Restart=on-failure`; `systemctl --user enable --now gsbwifi-alive`. macOS `launchd`, Windows Görev Zamanlayıcı oturum açınca. Root gerekmez. Konsol ilerlemesi yalnızca terminal; log dosyası sürer. Destek: `check --log-level debug`, `once`, `logs inspect`, `logs --export`. NerveDispatch/wifiSentinel `status --json`, `paths --json`, `login-now`, `export-logs`, `WIFISENTINEL_PORTAL_HELPER_STATUS_CMD`; canlı kontrol kurulu araç ister.

## 7. Güvenlik ve Kırmızı Çizgiler

1. `login_url` **yalnızca HTTPS**; HTTP kimlik reddedilir.
2. **TLS doğrulaması daima açık.** `InsecureSkipVerify`; öz-imzalı veya yanlış host sertifikasına kimlik gitmez.
3. **Yalnızca portal host.** Kimlik `login_url` host'una; cross-host redirect reddi; iletim yok.
4. **Yönlendirme takip edilmez.** Same-host login yönlendirmesi hata belirteci aranır; diğerleri sınıflandırılır.
5. **Proxy alınmaz.** Ortam/sistem proxy kimliği başka yere yönlendiremez. CAPTCHA / OTP otomasyonu; insan doğrulama atlatma yok.
6. **Şifre sızıntısı yok.** Kimlik maskelenir; log export düzeltilir; `.env` `0600`. `--password` argv/geçmiş; gizli giriş ya da `--password-stdin`.
7. **KVKK dostu log.** T.C. Kimlik No checksum maskesi; hassas alan scrub; portal gövdesi yok. `logs --export`, hostname, kullanıcı, SSID/BSSID/MAC, IP, e-posta, sır anonimler; `strict` `***`; `--yes`. `.env`, log, `state.json`, kimlik yalnızca yerel.
8. **Wi-Fi karışmaz.** Adaptör, öncelik, SSID geçiş, failover yok. Depoya gizli bilgi konmaz. `sudo`. Hatalar gizlenmez.

## 8. Proje Yapısı (Ana Dizin)

[`docs/STRUCTURE.md`](./docs/STRUCTURE.md). Kök:

- [`cmd/`](./cmd/); [`cmd/gsbwifi-alive/`](./cmd/gsbwifi-alive/) `internal/cli`.
- [`internal/`](./internal/): `cli`, `config`, `daemon`, `fsutil`, `logx`, `netinfo`, `plugin`, `portal`.
- [`launchers/`](./launchers/); [`scripts/`](./scripts/); [`scripts/build.sh`](./scripts/build.sh).
- [`docs/`](./docs/): `TODO`, `TODO.DONE`, `NOTES`, `STRUCTURE`, `LOGGING`.
- [`dist/`](./dist/); [`config.example.yaml`](./config.example.yaml); [`.env.example`](./.env.example).
- [`plugin.yaml`](./plugin.yaml); [`Makefile`](./Makefile); [`CHANGELOG.md`](./CHANGELOG.md); [`LICENSE`](./LICENSE); [`plan.md`](./plan.md).
- [`README.md`](./README.md); [`README.tr.md`](./README.tr.md); [`.gitignore`](./.gitignore); [`.gitattributes`](./.gitattributes); [`.githooks/`](./.githooks/); [`.github/`](./.github/); [`.goreleaser.yaml`](./.goreleaser.yaml).
- [`go.mod`](./go.mod); [`go.sum`](./go.sum); `.gitignore`; binary commit edilmez.

## 9. Lisans

MIT; [`LICENSE`](./LICENSE).
