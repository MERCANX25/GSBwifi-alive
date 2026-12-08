# gsbwifi-alive

GSBWIFI captive portalı için otomatik oturum açma ve oturum canlı tutma (*keep-alive*) aracı.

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

### Kimlik bilgileri (`.env`)

En kolay yol (önerilen): binary ile kaydedin (dosya otomatik `0600` oluşturulur):

```bash
gsbwifi-alive config set
# istenirse:
# gsbwifi-alive config set --tc 12345678901 --password 'sifre'
# gsbwifi-alive config show
```

### Ayar dosyası (`config.yaml`)

TC/şifre dışındaki ayarları (kontrol aralığı, log seviyesi vb.) dosyadan yönetmek için:

```bash
gsbwifi-alive config init    # config dizinine config.yaml şablonu oluşturur
# sonra dosyayı düzenleyin (check_interval, log_level, target_ssid, portal...)
gsbwifi-alive config show    # etkin ayarları gösterir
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
icacls "%APPDATA%\gsbwifi-alive\.env" /inheritance:r /grant:r "%USERNAME%:R"
```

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

# Argümansız (çift tıklama / interaktif): ayarlı değilse kurulum sorar, sonra tek kontrol yapar
```

> İpucu: Argümansız çalıştırınca interaktif mod açılır; TC/şifre eksikse otomatik olarak `settings set` akışına yönlendirir. Windows'ta exe'ye çift tıklayınca açılan konsol pencere kapanmadan önce Enter bekler (çıktıyı görebilmeniz için).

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
| `3` | Bağlantı yok / portal tespit edilemedi |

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
    "last_login_at": "2026-12-08T01:40:12+03:00"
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
gsbwifi-alive logs --export --redact-level standard
```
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
- **Rastgele MAC:** Portal ağlarında rastgele MAC (randomized MAC) özelliğini kapatın; MAC değişimi aktif portal oturumunu düşürür.
- **`windows` ve `darwin`:** `plugin.yaml` içindeki `platforms` listesi yalnızca uçtan uca test edilmiş `GOOS` adlarını içerir (şu an `[linux]`). Diğer platformlar için binary üretilir; saha testleri tamamlandıkça listeye eklenir.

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
