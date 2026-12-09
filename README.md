# gsbwifi-alive

|              |                                                                                 |
| ------------ | ------------------------------------------------------------------------------- |
| **Author**   | [Mefamex](https://github.com/Mefamex)                                           |
| **Website**  | [https://www.mefamex.com/](https://www.mefamex.com/)                            |
| **License**  | MIT                                                                             |
| **Created**  | 2026-12-08                                                                      |
| **Updated**  | 2026-12-09                                                                      |
| **Stack**    | Go 1.24, standard library + `gopkg.in/yaml.v3`, `CGO_ENABLED=0`                |
| **Platform** | Linux, macOS, Windows                                                           |
| **Status**   | Active Development                                                              |
| **Template** | [mfmx-project-conventions](https://github.com/Mefamex/mfmx-project-conventions) |

GSBWIFI captive portalı için otomatik oturum açma ve oturum canlı tutma (*keep-alive*) aracı. Portal girişini dener, bağlantıyı sürekli kontrol eder, ayarları kolayca yönetir ve `wifiSentinel` / `NerveDispatch` için güvenli JSON durum sözleşmesi sunar; tek statik binary olarak çalışır.

> **Starting a session (developer or AI agent):** All working documents live under [`docs/`](./docs/). Read [`docs/TODO.md`](./docs/TODO.md), [`docs/NOTES.md`](./docs/NOTES.md), and [`docs/STRUCTURE.md`](./docs/STRUCTURE.md) in order. Rules live under `docs/standards/` in the linked conventions repository; no private local notes are required.

`python-GSBwifi-alive` projesinin Python / `uv` / `.venv` bağımlılığı olmadan, tek çalıştırılabilir binary (`CGO_ENABLED=0`) olarak Go ile yazılmış yeni nesil sürümüdür.

## Özellikler

- **Tek binary, sıfır çalışma zamanı bağımlılığı:** `linux`, `windows`, `darwin` için `CGO_ENABLED=0` ile derlenir.
- **SSID bağımlılığı olmadan portal tespiti:** Bağlantı testinin döndürdüğü `302 Location` başlığındaki host, yapılandırılmış `login_url` host'u ile eşleşirse portal girişi tetiklenir. `target_ssid` yalnızca isteğe bağlı bir filtredir; Windows 11 (24H2+) ve macOS 14+ konum izni kısıtları sorun olmaz.
- **Evil Twin sertleştirmesi:** Giriş yalnızca HTTPS üzerinden yapılır, TLS doğrulaması asla kapatılmaz, kimlik bilgileri yalnızca yapılandırılmış portal host'una gönderilir ve yönlendirmeler hiçbir koşulda takip edilmez.
- **CAPTCHA politikası:** CAPTCHA / OTP / insan doğrulaması tespit edilirse çözülmez; istemci geri çekilir (*backoff*) ve durumu `captcha_required` olarak raporlar.
- **Görev alanı ayrımı:** Wi-Fi adaptörünü kapatıp açmaz, ağ önceliğine karışmaz, başka ağa geçiş (*failover*) yapmaz. Bu sorumluluklar `wifiSentinel`'e aittir.
- **Makine okunur sözleşme:** `status --json` ve `paths --json`, `NerveDispatch` eklenti sistemi ve `wifiSentinel` `portal_helper_status_cmd` entegrasyonu ile uyumludur.
- **KVKK dostu loglama:** T.C. Kimlik No checksum doğrulamasıyla maskelenir, portal yanıt gövdeleri loglanmaz; `logs --export` anonim destek paketi üretir.

## Güvenlik modeli

`Login()` aşağıdaki değişmezleri uygular; bunlar yapılandırma ile geçersiz kılınamaz:

1. **Yalnızca HTTPS:** `login_url` şeması `https` değilse istek reddedilir.
2. **TLS doğrulaması açık:** `InsecureSkipVerify` her zaman `false`; öz-imzalı / sahte sertifikalı erişim noktalarına kimlik gönderilmez.
3. **Yalnızca portal host'u:** Kimlik bilgileri yalnızca `login_url` host'una gönderilir.
4. **Yönlendirme takibi yok:** `http.Client` yönlendirmeleri hiç takip etmez. Host-dışı `Location` değerleri `cross_host_redirect` olarak raporlanır; kimlik yeniden gönderilmez.
5. **Ortam proxy'leri yok sayılır:** Portal trafiği sistem proxy ayarlarıyla başka bir yere yönlendirilemez.

Ek olarak süreç `sudo` / `pkexec` gerektirmez; tüm ağ erişimi kullanıcı düzeyindedir.

## Çift tıklayarak çalıştırma

Proje dizinine `scripts/build.sh` ile `dist/` buildleri alınabilir; hazır release paketlerinde platform başlatıcıları binary ile aynı klasördedir. Terminal açmak veya kapanan konsolu okumak için:

| Platform | Ne çift tıklanır? | Ne olur? |
| :--- | :--- | :--- |
| **Windows** | `gsbwifi-alive.exe` veya `gsbwifi-alive.cmd` | Konsol açılır; eksik TC/şifre gizli olarak istenir, sonra sürekli koruma (`run`) başlar. Her döngüde tek satır özet görünür. Durdurmak için pencereyi kapatın veya Ctrl+C; çıkışta Enter / `pause` bekler. |
| **macOS** | `gsbwifi-alive.command` | Finder Terminal'i açar; eksik ayarlarda kurulum sorar, sonra sürekli korumayı başlatır; sonunda Enter bekler. İmzasız dosyada Gatekeeper kısıtı için aşağıdaki notlara bakın. |
| **Linux** | `gsbwifi-alive.desktop` veya `gsbwifi-alive-launcher.sh` | `.desktop` `Terminal=true` ile terminalde açar; shell launcher çalıştırılabilir olmalı (`chmod +x`); sonunda Enter bekler. Dosya yöneticilerinin `.desktop` güven sorusu sorabildiğini unutmayın. |

> Linux `.desktop` dosyasını binary ile aynı klasörde tutun; başka bir yere (ör. `~/.local/share/applications`) kopyalarsanız `Exec` yolu bozulur. İlk açılışta dosya yöneticisi "Güven / Çalıştırmaya izin ver" sorabilir.

Argümansız çalıştırmada kimlikler eksikse gizli `settings set` akışı başlar; kimlikler hazırsa sürekli koruma (`run`) ön planda başlar ve her döngüde tek satır insan okunur özet basar. Pencere açık kaldığı sürece koruma devam eder. Terminal olmadan (servis/pipe/SSH otomasyonu) argümansız çağrı çalışmaz; önce `gsbwifi-alive settings set`, sonra `run`/`once` çalıştırın.

## Kurulum

### Hazır binary

Sürüm arşivleri (`gsbwifi-alive_<sürüm>_<os>_<arch>.tar.gz` / windows için `.zip`) ve `checksums.txt` GitHub Releases üzerinden indirilir.

```bash
sha256sum -c checksums.txt --ignore-missing
tar -xzf gsbwifi-alive_*_linux_amd64.tar.gz
install -m 0755 gsbwifi-alive ~/.local/bin/
```

### Kaynaktan derleme

Go 1.24+ gerekir.

```bash
git clone https://github.com/Mefamex/GSBwifi-alive.git
cd GSBwifi-alive
make build      # CGO_ENABLED=0, -trimpath
make test
```

## Yapılandırma

### Dizinler

`gsbwifi-alive paths --json` platforma uygun gerçek yolları döndürür:

| Amaç | Linux | macOS | Windows |
| :--- | :--- | :--- | :--- |
| config | `~/.config/gsbwifi-alive` | `~/Library/Application Support/gsbwifi-alive` | `%APPDATA%\gsbwifi-alive` |
| state | `~/.local/state/gsbwifi-alive` (veya `$XDG_STATE_HOME`) | `~/Library/Application Support/gsbwifi-alive` | `%LOCALAPPDATA%\gsbwifi-alive` |
| log | `<state>/logs` | `~/Library/Logs/gsbwifi-alive` | `%LOCALAPPDATA%\gsbwifi-alive\logs` |

### Kimlik bilgileri ve ayarlar

En kolay yol (önerilen): `settings` / `config` ile kaydedin (dosya otomatik `0600` oluşturulur; var olan ilgili satırlar güncellenir, diğer `.env` satırları korunur):

```bash
gsbwifi-alive settings set                 # TC/şifreyi sorar
gsbwifi-alive settings                     # ayarları maskeli gösterir
gsbwifi-alive settings show                # aynı durum kontrolü
gsbwifi-alive settings path                # config.yaml / .env / config_dir
gsbwifi-alive settings init                # config.yaml şablonu oluşturur
```

**Sık senaryolar:**

```bash
# Bir kez kimlik ayarla; sonra çalıştır
gsbwifi-alive settings set
gsbwifi-alive once

# Kimliği flag'lerle ver. --password komut geçmişine ve ps çıktısına düşer;
# tercih edilen yol etkileşimli giriş ya da --password-stdin'dir.
gsbwifi-alive settings set --tc <11-haneli-tc> --password 'sifre'
gsbwifi-alive settings set --tc-kimlik <11-haneli-tc> --sifre 'sifre'

# Şifreyi terminal echo/argv ile vermemek için stdin kullan
printf 'sifre\n' | gsbwifi-alive settings set --tc <11-haneli-tc> --password-stdin

# Sadece değiştirmek istediğinizi verin; kayıtlı diğer kimlik varsa korunur
gsbwifi-alive settings set --password 'yeni-sifre'
gsbwifi-alive settings set --tc <11-haneli-tc>

# Özel config konumu; .env bu dosyanın klasöründeki .env'dir
gsbwifi-alive settings set --config /özel/yol/config.yaml

# Ortam değişkenleriyle geçici/servis kullanımı
GSBWIFI_TC_KIMLIK=<11-haneli-tc> GSBWIFI_SIFRE='sifre' gsbwifi-alive once

# Ayar şablonunu oluştur/düzenle; mevcut dosya korunur
gsbwifi-alive settings init
# varsa üzerine yazmak için: gsbwifi-alive settings init --force
```

Sırlar çıktıda maskelenir. `settings set` yalnızca config dizinindeki `.env` veya `--config` ile verilen dosyanın klasöründeki `.env` dosyasına yazar; çalışma dizinindeki `.env` asla okunmaz/yazılmaz. `GSBWIFI_*` ortam değişkenleri dosya değerlerini ezer.

`config` komutu `settings` için kalıcı takma addır. `settings` argümansız kullanım `show` gösterir.

### Ayar dosyası (`config.yaml`)

TC/şifre dışındaki ayarları (kontrol aralığı, log seviyesi vb.) dosyadan yönetmek için:

```bash
gsbwifi-alive settings init    # config dizinine config.yaml şablonu oluşturur
# sonra dosyayı düzenleyin (check_interval, log_level, target_ssid, portal...)
gsbwifi-alive settings show    # etkin ayarları gösterir
```

Elle ayarlamak isterseniz şablonu kopyalayın:

```bash
mkdir -p ~/.config/gsbwifi-alive
cp .env.example ~/.config/gsbwifi-alive/.env
chmod 600 ~/.config/gsbwifi-alive/.env
# .env içindeki iki satırı düzenleyin:
#   GSBWIFI_TC_KIMLIK=...
#   GSBWIFI_SIFRE=...
```

Windows'ta dosya izinlerini yalnızca geçerli kullanıcıya kısıtlayın:

```bat
icacls "%APPDATA%\gsbwifi-alive\.env" /inheritance:r /grant:r "%USERNAME%:R,W"
```

Varsayılan konum (`%APPDATA%`) yalnızca sizin hesabınıza açıktır. `--config` ile `%APPDATA%` dışında bir klasör kullanırsanız `.env` başka kullanıcılara açık kalabilir; yukarıdaki `icacls` komutunu o klasördeki `.env` için de çalıştırın. Program bu durumda tek satır uyarı basar.

**Katı kural:** `.env` yalnızca config dizininden okunur. Çalışma dizinindeki (repo kökü gibi) `.env` **asla** okunmaz; böylece yanlışlıkla commit edilmesi veya başka bir sürecin kimlikleri kapması engellenir.

### `config.yaml` (isteğe bağlı)

Tüm ayarların varsayılanları üretim değerleridir. Yalnızca değiştirmek istediklerinizi yazın:

```yaml
target_ssid: ""            # boş = SSID filtresi yok
check_interval: 60         # saniye, en az 5
portal:
  login_url: "https://wifi.gsb.gov.tr/j_spring_security_check"
  logout_url: "https://wifi.gsb.gov.tr/logout"
  test_url: "http://connectivitycheck.gstatic.com/generate_204"
  username_field: "j_username"
  password_field: "j_password"
  success_text: "giriş başarılı"
```

Yapılandırma önceliği: **`GSBWIFI_*` ortam değişkenleri > `config_dir/.env` > `config.yaml` > varsayılanlar.**

### Ortam değişkenleri

| Değişken | Ayar |
| :--- | :--- |
| `GSBWIFI_TC_KIMLIK` | T.C. Kimlik No |
| `GSBWIFI_SIFRE` | Şifre |
| `GSBWIFI_TARGET_SSID` | İsteğe bağlı SSID filtresi |
| `GSBWIFI_CHECK_INTERVAL` | Kontrol aralığı (sn, en az 5) |
| `GSBWIFI_LOG_LEVEL` | Log seviyesi (`debug`, `info`, `warn`, `error`) |
| `GSBWIFI_LOGIN_URL` | Portal giriş URL'i (HTTPS zorunlu) |
| `GSBWIFI_LOGOUT_URL` | Portal çıkış URL'i |
| `GSBWIFI_TEST_URL` | Bağlantı test URL'i |
| `GSBWIFI_USERNAME_FIELD` | Kullanıcı adı form alanı |
| `GSBWIFI_PASSWORD_FIELD` | Şifre form alanı |
| `GSBWIFI_SUCCESS_TEXT` | Başarı yanıt metni |
| `GSBWIFI_CONFIG` | Alternatif `config.yaml` yolu |

### Python sürümünden geçiş

- `config.ini` **çalışma zamanında okunmaz.** `[Settings]` değerlerini `config.yaml` veya `GSBWIFI_*` ortam değişkenlerine bir kez taşıyın.
- `[Credentials]` değerlerini `config_dir/.env` dosyasına taşıyın.
- `--speed` ve `--full-cycle` v0.1 kapsamında yoktur.

## Kullanım

```bash
gsbwifi-alive settings init           # config.yaml şablonunu oluştur (ayarlar için)
gsbwifi-alive settings set            # TC/şifreyi sorar ve config_dir/.env'ye kaydeder
gsbwifi-alive settings                # ayarları gösterir (sırlar maskeli)
gsbwifi-alive run                     # sürekli çalış (ön planda)
gsbwifi-alive once                    # tek kontrol, gerekirse giriş

# Argümansız (çift tıklama / interaktif): ayarlı değilse kurulum sorar, sonra sürekli korumayı başlatır
```

> İpucu: Argümansız çalıştırınca interaktif mod açılır; TC/şifre eksikse gizli `settings set` akışına yönlendirir, sonra sürekli korumayı başlatır. Windows'ta exe'ye çift tıklayınca açılan konsol pencere kapanmadan önce Enter bekler (çıktıyı görebilmeniz için).

```bash
gsbwifi-alive status              # son durum
gsbwifi-alive status --json       # makine okunur durum
gsbwifi-alive check               # canlı teşhis
gsbwifi-alive check --test-login  # gerçek giriş denemesi
gsbwifi-alive check --test-logout # gerçek çıkış denemesi
gsbwifi-alive paths --json        # platform yolları
gsbwifi-alive logs                # son 20 log satırı (--tail N)
gsbwifi-alive logs --export       # anonim destek paketi (onaylı)
gsbwifi-alive logout              # portaldan çıkış (test)
```

Eski Python bayrakları alias olarak çalışır: `--daemon`/`-d`, `--once`/`-o`, `--status`/`-s`, `--logout`/`-l`, `--config`/`-c`, `--version`/`-V`.

### Çıkış kodları

| Kod | Anlam |
| :--- | :--- |
| `0` | Başarılı / çevrimiçi |
| `1` | Yapılandırma, G/Ç veya genel hata |
| `2` | Portal girişi başarısız (`login_failed`, `captcha_required`) |
| `3` | Bağlantı yok veya portal tespit edildi ama oturum açılmadı (`check` portal bulduğunda da 3 döner) |

### `status --json` sözleşmesi

`status` hızlıdır: ağ isteği atmaz, `state.json` dosyasını okur ve PID canlılığı ile `running` alanını doğrular. Bu nedenle `wifiSentinel` portal lütuf süresinde güvenle çağırabilir.

```json
{
  "schema_version": 1,
  "version": "0.1.0",
  "running": true,
  "state": "connected",
  "last_check_at": "2026-12-08T02:15:00+03:00",
  "last_error": "",
  "details": {
    "os": "linux",
    "arch": "amd64",
    "pid": 12345,
    "current_ssid": "GSBWIFI",
    "target_ssid": "",
    "on_target_network": true,
    "internet_online": true,
    "last_login_at": "2026-12-08T01:40:12+03:00",
    "stale": false
  }
}
```

Kanonik `state` değerleri: `connected`, `portal_login_needed`, `login_in_progress`, `captcha_required`, `login_failed`, `disconnected`.

`last_error` sabit ve sınıflandırılmıştır: `""`, `tls_error`, `timeout`, `cross_host_redirect`, `invalid_credentials`, `captcha_required`, `http_error`, `network_error`. Ham portal mesajları veya yanıt gövdeleri bu alana yazılmaz.

### `paths --json` sözleşmesi

```json
{
  "config_dir": "…/gsbwifi-alive",
  "log_dir": "…/gsbwifi-alive/logs",
  "state_dir": "…/gsbwifi-alive",
  "config_file": "…/gsbwifi-alive/config.yaml",
  "env_file": "…/gsbwifi-alive/.env"
}
```

Gerçek çıktıda `…` yerine OS API'sinden çözülen tam yol döner.

## Servis olarak çalıştırma

### Linux (systemd user service)

`~/.config/systemd/user/gsbwifi-alive.service`:

```ini
[Unit]
Description=GSBWIFI Alive captive portal keep-alive
After=network-online.target

[Service]
Type=simple
ExecStart=%h/.local/bin/gsbwifi-alive run
Restart=on-failure
RestartSec=30

[Install]
WantedBy=default.target
```

```bash
systemctl --user daemon-reload
systemctl --user enable --now gsbwifi-alive
journalctl --user -u gsbwifi-alive -f
```

`sudo` gerekmez. Sistem geneli servis kurmak istiyorsanız kullanıcı adına ayrı bir unit yazın; `root` altında çalıştırmak gerekli değildir.

### macOS (launchd) ve Windows

- macOS: `~/Library/LaunchAgents` altında `ProgramArguments` ile `gsbwifi-alive run` çalıştıran bir plist.
- Windows: Görev Zamanlayıcı'da "kullanıcı oturum açtığında" tetiklenen, `gsbwifi-alive.exe run` çalıştıran görev.

## NerveDispatch ve wifiSentinel entegrasyonu

- Kökteki `plugin.yaml` (`schema_version: 1`) `NerveDispatch` tarafından otomatik tanınır.
- `wifiSentinel` için:

```bash
export WIFISENTINEL_PORTAL_HELPER_STATUS_CMD="gsbwifi-alive status --json"
```

`wifiSentinel` `login_in_progress` / `portal_login_needed` görürse lütuf süresini uzatır; `captcha_required` / `login_failed` görürse beklemeden failover veya `PORTAL_BLOCKED` kararı verebilir.

Bağlantı yokken 10 saniyede bir kontrol edilir; böylece wifiSentinel'in 75 saniyelik lütuf süresi içinde giriş tamamlanır.

## Loglar, KVKK ve destek paketi

- Loglar platform standardındaki log dizinine yazılır: dosya başına **5 MB**, en fazla **5 dosya**.
- Her satır RFC3339 zaman damgası ve `app`, `version`, `os`, `arch`, `component` alanlarını içerir.
- Seviye `config.yaml` içindeki `log_level` veya `GSBWIFI_LOG_LEVEL` ile ayarlanır (`debug|info|warn|error`). Tek seferlik çalıştırmalarda `--log-level debug` ile ayrıntı artırılabilir; `debug` modunda kaynak dosya/satır bilgisi de eklenir.
- **Portal yanıt gövdeleri asla loglanmaz.** `Secret` tipi ve checksum doğrulamalı T.C. Kimlik filtresi kimlik bilgilerini maskeler.
- Sorun giderme için tipik akış:

```bash
gsbwifi-alive check --log-level debug
gsbwifi-alive once --log-level debug
gsbwifi-alive logs --tail 100
gsbwifi-alive logs inspect
gsbwifi-alive logs inspect --file gsbwifi-alive.log
gsbwifi-alive logs inspect --json
gsbwifi-alive logs inspect --error-code invalid_credentials
gsbwifi-alive logs inspect --component daemon --phase login
gsbwifi-alive logs inspect --file /paylasilan/gsbwifi-alive.log
# paylaşım için: gsbwifi-alive logs --export --redact-level standard
```

Ayrıntılı alan haritası, sorun kodları + safe `reason`, `cycle_id`, `phase`, log teşhisi ve güvenli paylaşım için [`docs/LOGGING.md`](./docs/LOGGING.md).
- `logs --export` son logları, OS/sürüm bilgisini ve maskelenmiş yapılandırma özetini toplar; paket oluşturulmadan önce anonimleştirilmiş önizleme gösterilir ve onay istenir (`--yes` ile atlanır).
  - `--redact-level standard`: Dışa aktarım başına rastgele tuz ile deterministik kısa karma (`[redacted:7f3a]`). Aynı paket içinde korelasyon korunur, farklı paketler arasında eşleştirme yapılamaz.
  - `--redact-level strict`: Her hassas değer `***`.
  - SSID, BSSID/MAC, IP adresleri, kullanıcı adı, hostname ve e-posta adresleri anonimleştirilir.
- **KVKK notu:** Kimlik bilgileri yalnızca yerel `config_dir/.env` dosyasında veya ortam değişkenlerinde saklanır; üçüncü taraflara aktarılmaz, hiçbir sunucuya gönderilmez. Tek ağ isteği yapılandırılmış portal ve bağlantı testi adreslerinedir.

## Platform notları

- **İmzasız binary:** Release binary'leri kod imzasızdır. Windows SmartScreen, macOS Gatekeeper uyarı verebilir:
  - macOS: `xattr -d com.apple.quarantine gsbwifi-alive`
  - Windows: "Daha fazla bilgi" → "Yine de çalıştır"; kurumsal dağıtımda kod imzalama önerilir.
- **Konum izni:** Windows 11 (24H2+) ve macOS 14+ konum izni olmadan SSID okumaz. Varsayılan `302 Location` host eşleşmesi SSID gerektirmediği için uygulama ek izin olmadan çalışır. `target_ssid` filtresi kullanırsanız bu platformlarda konum izni gerekebilir; SSID `<redacted>` dönerse istemci bunu `location permission` olarak raporlar ve giriş denemez.
- **Windows SSID kod sayfası:** `netsh` çıktısı sistemin OEM kod sayfasındadır; Türkçe karakterli SSID'ler bozuk okunabilir ve `target_ssid` eşleşmeyebilir. Bu yüzden `target_ssid` boş bırakılması önerilir.
- **macOS 15+ SSID:** `networksetup` konum izni olmadan bağlıyken bile "not associated" dönebilir. `target_ssid` için konum izni gerekir; boş bırakın.
- **Rastgele MAC:** Portal ağlarında rastgele MAC (randomized MAC) özelliğini kapatın; MAC değişimi aktif portal oturumunu düşürür.
- **`windows` ve `darwin`:** `plugin.yaml` içindeki `platforms` listesi yalnızca uçtan uca test edilmiş `GOOS` adlarını içerir (şu an `[linux]`). Diğer platformlar için binary üretilir; saha testleri tamamlandıkça listeye eklenir.

## Proje dizini

Full map: [`docs/STRUCTURE.md`](./docs/STRUCTURE.md). Root-level:

- [`cmd/`](./cmd/) — minimal CLI entrypoints; `cmd/gsbwifi-alive/main.go` calls `internal/cli`.
- [`internal/`](./internal/) — application packages: `cli`, `config`, `daemon`, `logx`, `netinfo`, `plugin`, `portal`.
- [`launchers/`](./launchers/) — Windows/macOS/Linux double-click launcher templates.
- [`scripts/`](./scripts/) — reproducible build + packaging tools; `scripts/build.sh`.
- [`docs/`](./docs/) — tasks, notes, structure; `TODO`, `TODO.DONE`, `NOTES`, `STRUCTURE`.
- [`config.example.yaml`](./config.example.yaml) — tracked config template; real `config.yaml` stays local.
- [`.env.example`](./.env.example) — tracked credential template; real `.env` stays local.
- [`plugin.yaml`](./plugin.yaml) — NerveDispatch plugin manifest.
- [`Makefile`](./Makefile) — build/test/lint + dist convenience.
- [`dist/`](./dist/) — generated release artifacts (not tracked).
- [`plan.md`](./plan.md) — original design/acceptance plan.

## Geliştirme

```bash
make hooks        # .githooks/pre-commit kancasını etkinleştir
make test         # go test ./...
make test-race    # go test -race ./...
make lint         # gofmt + go vet (+ varsa golangci-lint)
make build
```

Pre-commit kancası `.env` / `*.log` dosyalarını, checksum geçerli T.C. Kimlik No'ları, kişisel mutlak yolları, özel anahtarları ve token kalıplarını reddeder. CI ayrıca `gitleaks` çalıştırır.

## Lisans

MIT — bkz. [LICENSE](LICENSE).
