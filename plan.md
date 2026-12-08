# `gsbwifi-alive` — Go Geçiş ve Modüler Eklenti Mimari Planı

> **Durum:** Tasarım & Uygulama Planı (`2026-12-08`)  
> **Hedef Repo:** `GSBwifi-alive` (GitHub Public — Sıfır Eski Geçmiş)  
> **Referans Kaynaklar:** `python-GSBwifi-alive` (mevcut Python pilotu) & `NerveDispatch` Eklenti Sistemi (`eklenti-sistemi.md`)

---

## 1. Amaç, Niyet ve Kapsam

`gsbwifi-alive`, GSBWIFI captive portalı için otomatik oturum açma ve oturumu canlı tutma (*keep-alive*) aracıdır. Mevcut `python-GSBwifi-alive` projesinin **Python / `uv` / `.venv` bağımlılığı olmadan**, tek çalıştırılabilir binary (`CGO_ENABLED=0`) olarak **Go** diline taşınmış, cross-platform ve `NerveDispatch` eklenti sözleşmesiyle tam uyumlu yeni nesil sürümüdür.

### Temel İlkeler
1. **Tek Binary & Sıfır Bağımlılık (`CGO_ENABLED=0`):**
   - Son kullanıcı Python, `uv` veya sanal ortam kurmadan `linux`, `windows` ve `darwin` üzerinde tek bir binary ile çalıştırabilmelidir.
   - Çapraz derlemeyi (`GOOS=linux|windows|darwin`) bozacak C/CGO bağımlılıkları kullanılmaz.
2. **Public Repo & Sıfır Eski Git Geçmişi:**
   - Hedef repo **sıfır eski git geçmişiyle** başlatılır. `python-GSBwifi-alive` geçmişi kesinlikle aktarılmaz; eski commit'lerde yerel dosya yolları, kullanıcı adları veya hassas veri kalma riski sıfırlanır.
3. **Kesin Görev Alanı Ayrımı (`wifiSentinel` ile Birlikte Çalışma):**
   - `gsbwifi-alive` Wi-Fi adaptörünü kapatıp açmaz, ağ önceliğine karışmaz, başka Wi-Fi ağlarına geçiş (*failover*) yapmaz (bu sorumluluklar `wifiSentinel`'e aittir).
   - **SSID Bağımlılığı Olmadan Portal Tespiti:** Varsayılan olarak captive portal tespiti, bağlantı testinin döndürdüğü `302 Location` başlığındaki host'un yapılandırılmış `login_url` host'u ile eşleşmesine dayanır. Bu sayede Windows 11 (24H2+) ve macOS 14+ (`darwin`) konum izni kısıtlamaları sorun olmaktan çıkar. `target_ssid` yalnızca isteğe bağlı bir filtre olarak sunulur.
   - `NerveDispatch` olmadan da **tek başına (standalone)** tam işlevsel çalışır; `NerveDispatch` içine eklenti olarak eklendiğinde ise `plugin.yaml` sözleşmesiyle ve `wifiSentinel`'in `portal_helper_status_cmd` entegrasyonuyla (`status --json`) uyumlu çalışır.

---

## 2. Mevcut Python (`python-GSBwifi-alive`) → Go Geçiş Envanteri

| Bileşen / Özellik | Mevcut Python (`python-GSBwifi-alive`) | Hedef Go (`gsbwifi-alive`) | Değişiklik / İyileştirme Notu |
| :--- | :--- | :--- | :--- |
| **Ana CLI** (`cli.py`) | `gsbwifi-alive` (`--daemon`/`-d`, `--once`/`-o`, `--status`/`-s`, `--logout`/`-l`, `--config`/`-c`, `--version`/`-V`) | Alt komutlar birincil (`run`, `once`, `status`, `logout`, `check`, `paths`, `logs`); eski bayraklar (`--daemon`/`-d`, `--once`/`-o`, `--status`/`-s`, `--logout`/`-l`) yalnızca alias | Modern alt komut yapısı birincil arayüz olur; geriye dönük CLI uyumluluğu alias bayraklarla korunur. |
| **Test/Kontrol CLI** (`test_cli.py`) | Ayrı entry-point: `gsbwifi-check` (`--speed`, `--test-login`, `--test-logout`, `--full-cycle`, `--config`, `--version`) | Tek binary altında `gsbwifi-alive check` alt komutu (`--test-login`, `--test-logout`) | Ayrı binary dağıtma karmaşası kalkar. **v0.1 sadeleştirmesi:** `--speed` ve `--full-cycle` v0.1 kapsamından çıkarılmıştır. |
| **Yapılandırma** (`config.py`) | `.env` (`GSBWIFI_TC_KIMLIK`, `GSBWIFI_SIFRE`) + `config.ini` + `GSBWIFI_*` env override | `internal/config`: Env (`GSBWIFI_*`) > `config_dir/.env` > `config.yaml` | **v0.1 sadeleştirmesi:** Çalışma zamanında `config.ini` okuma kaldırılmıştır (README'de yalnızca tek seferlik geçiş notu yer alır). `.env` **yalnızca** `paths --json` içindeki `config_dir`'den okunur, CWD'den asla okunmaz. |
| **SSID Tespiti** (`network.py`) | Yalnızca `linux`: `nmcli -t -f active,ssid dev wifi` ve `iwgetid -r` fallback | `internal/netinfo`: OS bazlı build-tag adaptörleri (`ssid_linux.go`, `ssid_windows.go`, `ssid_darwin.go`) — **isteğe bağlı filtre** | Portal tespiti `302 Location` host eşleşmesiyle yapıldığı için SSID zorunlu değildir; `target_ssid` doldurulursa isteğe bağlı filtre olarak çalışır. |
| **İnternet Kontrolü** (`network.py`) | `requests.get(test_url, timeout=10)` → `status in (200, 204)` | `internal/portal`: `http.Client` ile `CheckRedirect` engelli GET (`204`/`200` online; `302 Location` host = `login_url` host ise portal) | **Kritik düzeltme:** Yönlendirmeler takip edilmez. `302 Location` host'unun `login_url` host'uyla eşleşmesi doğrulanır; eşleşmeyen yönlendirmeler portal girişi tetiklemez. |
| **Giriş / Çıkış** (`auth.py`) | `POST login_url` (`j_username`, `j_password`, `allow_redirects=False`) | `internal/portal`: Sertleştirilmiş `Login()` / `Logout()` | **Evil Twin & Kimlik Güvenliği:** `Login()` **yalnızca HTTPS** zorlar, TLS doğrulamasını **asla** kapatmaz, kimlik bilgilerini **yalnızca** yapılandırılmış `login_url` host'una gönderir ve host-dışı yönlendirmeleri **asla** takip etmez (kod içinde sabit, config ile geçersiz kılınamaz). |
| **Daemon Döngüsü** (`daemon.py`) | `STOP_EVENT.wait(interval)` ile `SIGINT`/`SIGTERM` yakalama | `internal/daemon`: `signal.NotifyContext` + `time.NewTicker` ile temiz kapanma | Her döngü sonucu yapılandırılmış `slog` ile loglanır ve `status --json` için atomik durum dosyasına (`state.json`) işlenir. |
| **Loglama** | `stderr` üzerine ham `print()` çıktıları | `internal/logx`: RFC3339 `slog`, rotasyon, `Secret` maskeleme, `logs --export` | Kaynakta gizli veri ve 11 haneli TC checksum maskelemesi; portal yanıt gövdeleri asla loglanmaz. |

---

## 3. Hedef Modüler Go Paket Mimarisi

```text
GSBwifi-alive/
├── cmd/
│   └── gsbwifi-alive/
│       └── main.go              # Alt komut yönlendirici, alias bayraklar, exit kodları
├── internal/
│   ├── config/
│   │   ├── config.go            # Config yapıları, doğrulama, varsayılanlar
│   │   ├── env.go               # Yalnızca config_dir/.env okuyucu + GSBWIFI_* env override
│   │   └── paths.go             # OS standardında config/log/state dizin çözücü
│   ├── netinfo/
│   │   ├── netinfo.go           # İsteğe bağlı SSIDProvider arayüzü ve yardımcılar
│   │   ├── ssid_linux.go        # nmcli / iwgetid uygulaması
│   │   ├── ssid_windows.go      # netsh wlan show interfaces (isteğe bağlı filtre)
│   │   └── ssid_darwin.go       # darwin Wi-Fi SSID adaptörü (isteğe bağlı filtre)
│   ├── portal/
│   │   ├── client.go            # CheckRedirect engelli, sıkı TLS HTTP istemcisi
│   │   └── portal.go            # CheckInternet (302 Location host eşleşmesi), Login, Logout, CAPTCHA tespiti
│   ├── daemon/
│   │   ├── daemon.go            # Periyodik döngü, ensureLoggedIn, signal.NotifyContext
│   │   └── state.go             # Runtime durum takibi (son kontrol, son giriş, sınıflandırılmış hata, PID)
│   ├── logx/
│   │   ├── secret.go            # slog.LogValuer / fmt.Stringer -> "***" maskeleme + TC checksum filtresi
│   │   ├── logger.go            # slog kurulumu, RFC3339, sürüm/OS/arch alanları
│   │   ├── rotate.go            # Boyut bazlı dosya rotasyonu (5 MB × son 5 dosya)
│   │   └── export.go            # logs --export (export-başına rastgele tuzlu deterministik/strict anonimleştirme)
│   └── plugin/
│       ├── paths.go             # `paths --json` çıktı şeması
│       └── status.go            # `status --json` ortak çekirdek çıktı şeması
├── .githooks/
│   └── pre-commit               # Gizli bilgi, TC Kimlik checksum, .env ve kişisel yol tarama kancası
├── .github/
│   └── workflows/
│       └── ci.yml               # lint, go test -race, CGO_ENABLED=0 build ve gitleaks taraması
├── .goreleaser.yaml             # Cross-platform build + checksums.txt
├── plugin.yaml                  # NerveDispatch uyumlu eklenti manifesti (schema_version: 1)
├── config.example.yaml          # Takip edilen örnek yapılandırma (placeholder içerir)
├── .env.example                 # Takip edilen kimlik şablonu
├── .gitignore                   # .env, *.log, dist/, yerel config.yaml koruması
├── go.mod
└── README.md
```

> **Paylaşılan Modül Notu:** 3. eklenti eklendiğinde ortak `logx`/`secret`/`export` kodu paylaşılan bir `plugin-kit` Go modülüne çıkarılacaktır.

### Bağımlılık Politikası
- Çekirdek ağ, HTTP, JSON, sinyal yönetimi ve `slog` için yalnızca Go standart kütüphanesi (`net/http`, `log/slog`, `encoding/json`, `os/signal`, `context`) kullanılır.
- Üçüncü parti paketler minimumda tutulur (yalnızca YAML ayrıştırma için `gopkg.in/yaml.v3` gibi kendini kanıtlamış saf Go paketleri).

---

## 4. `.env` Kimlik Yönetimi, Evil Twin Güvenliği ve KVKK İlkeleri

### 4.1. Kimlik Bilgileri (`.env` ve Ortam Değişkenleri)
- Kullanıcı **TC Kimlik No** ve **Şifre** bilgilerini `config_dir/.env` dosyasına veya ortam değişkenlerine kaydeder:
  - `GSBWIFI_TC_KIMLIK`
  - `GSBWIFI_SIFRE`
- **Katı `.env` Okuma Kuralı:** `.env` dosyası **yalnızca** `paths --json` ile belirlenen `config_dir` altından okunur; çalışma dizininden (CWD) **asla** okunmaz. Bu kural, `NerveDispatch` veya başka bir süreç eklentiyi repo dizininden başlattığında yanlışlıkla repo içine `.env` bırakılmasını ve commit edilmesini engeller.
- **Dosya İzinleri (POSIX & Windows):**
  - POSIX sistemlerde (`linux`, `darwin`) `.env` ve `config.yaml` için `0600` izinleri önerilir ve doğrulanır.
  - Windows (`windows`) üzerinde `0600` karşılığı olarak `icacls` ile miras devre dışı bırakılarak (`/inheritance:r`) yalnızca geçerli kullanıcıya okuma/yazma izni verilmesi belgelenir.
- Doğrulama (`Config.Validate()`) boş değerleri ve şablon yer tutucularını (`BURAYA_TC_YAZIN`, `your_tc_kimlik_number` vb.) reddeder.

### 4.2. Portala Özel Yapılandırma ve Evil Twin / Kimlik Güvenliği
- Kurum portallarına özel URL'ler, form alan adları ve yanıt kalıpları kullanıcı yapılandırmasından (`config.yaml` veya `GSBWIFI_*` env) okunur:
  - `target_ssid` (`GSBWIFI_TARGET_SSID`, isteğe bağlı — boş bırakıldığında SSID filtresi uygulanmaz)
  - `check_interval` (`GSBWIFI_CHECK_INTERVAL`, minimum `5` sn)
  - `portal.login_url` (`GSBWIFI_LOGIN_URL`, **HTTPS zorunlu**)
  - `portal.logout_url` (`GSBWIFI_LOGOUT_URL`)
  - `portal.test_url` (`GSBWIFI_TEST_URL`)
  - `portal.username_field` (varsayılan: `j_username`)
  - `portal.password_field` (varsayılan: `j_password`)
  - `portal.success_text` (varsayılan: `giriş başarılı`)
- **`Login()` Güvenlik Değişmezleri (Config ile Geçersiz Kılınamaz):**
  1. **Yalnızca HTTPS:** `login_url` şeması `https` değilse `Login()` isteği reddeder.
  2. **TLS Doğrulaması Asla Kapatılmaz:** `InsecureSkipVerify` her zaman `false` kalır; sahte/öz-imzalı sertifikalı Evil Twin erişim noktalarına kimlik gönderilmez.
  3. **Sadece Yapılandırılmış Portal Host'u:** Kimlik bilgileri yalnızca `login_url` içindeki hedef host'a gönderilir.
  4. **Host-Dışı Yönlendirme Takibi Yasak:** `Login()` hiçbir koşulda host-dışı yönlendirmeleri (*cross-host redirect*) takip etmez.
  5. **Portal Tespiti:** `CheckInternet()` sırasında `302` yanıtındaki `Location` başlığının host'u, yapılandırılmış `login_url` host'uyla eşleşiyorsa `portal_login_needed` durumuna geçilir.

### 4.3. CAPTCHA & Yayın Güvenliği Kararı
- **Karar:** Bu public repoda **CAPTCHA veya anti-bot doğrulamasını otomatik çözen/atan hiçbir mekanizma yer almayacaktır.**
- **Çalışma Zamanı Davranışı:** Portal yanıtında CAPTCHA, OTP veya insan doğrulaması tespit edilirse istemci *backoff* uygular, durumu `captcha_required` olarak raporlar ve kullanıcıya manuel giriş gerektiğini bildirir.

---

## 5. Genel `plugin.yaml` (`schema_version: 1`) ve Alt Komut Sözleşmesi

Kök dizinde yer alan `plugin.yaml`, `NerveDispatch` çekirdeği ve GUI "Eklentiler" sekmesi tarafından otomatik tanınır. Platform adları Go `GOOS` standardına (`linux`, `windows`, `darwin`) göre yazılır:

```yaml
# Bu eklenti tek başına çalışabildiği gibi NerveDispatch eklenti sistemiyle de uyumludur.
schema_version: 1
id: gsbwifi-alive
name: GSBWIFI Alive
version: 0.1.0
description: "GSBWIFI captive portal otomatik giriş ve oturum koruma aracı"
platforms: [linux] # Gerçek cihaz testleri tamamlandıkça windows, darwin eklenir

run:
  linux: ["./gsbwifi-alive", "run"]

status_cmd: ["./gsbwifi-alive", "status", "--json"]
paths_cmd: ["./gsbwifi-alive", "paths", "--json"]

config_schema:
  GSBWIFI_TC_KIMLIK:
    type: string
    secret: true
    required: true
    label: "T.C. Kimlik No"
  GSBWIFI_SIFRE:
    type: string
    secret: true
    required: true
    label: "GSBWIFI Şifre"
  target_ssid:
    type: string
    default: ""
    label: "Hedef Wi-Fi SSID (İsteğe Bağlı Filtre)"
  check_interval:
    type: integer
    default: 60
    min: 5
    label: "Kontrol Aralığı (sn)"
  login_url:
    type: string
    default: "https://wifi.gsb.gov.tr/j_spring_security_check"
    label: "Portal Giriş URL"
  logout_url:
    type: string
    default: "https://wifi.gsb.gov.tr/logout"
    label: "Portal Çıkış URL"
  test_url:
    type: string
    default: "http://connectivitycheck.gstatic.com/generate_204"
    label: "Bağlantı Test URL"
  username_field:
    type: string
    default: "j_username"
    label: "Kullanıcı Adı Form Alanı"
  password_field:
    type: string
    default: "j_password"
    label: "Şifre Form Alanı"
  success_text:
    type: string
    default: "giriş başarılı"
    label: "Başarı Yanıt Metni"

actions:
  - id: login-now
    label: "Şimdi Kontrol Et ve Giriş Yap"
    cmd: ["./gsbwifi-alive", "once"]
  - id: logout
    label: "Oturumu Kapat (Test)"
    cmd: ["./gsbwifi-alive", "logout"]
  - id: export-logs
    label: "Destek Log Paketi Oluştur"
    cmd: ["./gsbwifi-alive", "logs", "--export", "--redact-level", "standard"]

integrations:
  nervedispatch:
    compatible: true
    min_version: "0.1.0"
```

### `paths --json` Sözleşmesi
Platforma uygun gerçek yolları döndürür (örnek şablon):
```json
{
  "config_dir": "~/.config/gsbwifi-alive",
  "log_dir": "~/.local/state/gsbwifi-alive/logs",
  "state_dir": "~/.local/state/gsbwifi-alive",
  "config_file": "~/.config/gsbwifi-alive/config.yaml",
  "env_file": "~/.config/gsbwifi-alive/.env"
}
```
*(Gerçek çıktıda `~` yerine OS API'sinden çözülen tam yol döner.)*

### `status --json` Sözleşmesi (`wifiSentinel` Uyumlu Ortak Çekirdek)
Hem `NerveDispatch` UI kartı hem de `wifiSentinel`'in `portal_helper_status_cmd` entegrasyonu tarafından doğrudan okunabilen standart çekirdek alanlar:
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
- **Kanonik `state` Değerleri (küçük harf):** `connected`, `portal_login_needed`, `login_in_progress`, `captcha_required`, `login_failed`, `disconnected`.
- **`last_error` Kuralı:** Sabit, sınıflandırılmış hata dizeleri kullanılır (ör. `""`, `"tls_error"`, `"timeout"`, `"cross_host_redirect"`, `"invalid_credentials"`, `"captcha_required"`, `"http_error"`). Ham sunucu/portal mesajları veya yanıt gövdeleri `last_error` içine asla yazılmaz.

---

## 6. KVKK, Standart `slog` Loglama, Maskeleme ve `logs --export`

1. **Platform Standardında Log Dizini:**
   - **`linux`:** `$XDG_STATE_HOME/gsbwifi-alive/logs/` (yoksa `~/.local/state/gsbwifi-alive/logs/`)
   - **`windows`:** `%LOCALAPPDATA%\gsbwifi-alive\logs\`
   - **`darwin`:** `~/Library/Logs/gsbwifi-alive/`
2. **Biçim ve Rotasyon:**
   - Go standart `log/slog` kullanılır; her satırda **RFC3339 (saat dilimli)** zaman damgası, `version`, `os` ve `arch` alanları bulunur.
   - Boyut bazlı rotasyon uygulanır (dosya başına `5 MB`, son `5` dosya).
3. **KVKK & Kaynakta Gizlilik Maskeleme (`Secret` + TC Checksum Filtresi):**
   - **Portal yanıt gövdeleri asla loglanmaz.**
   - `internal/logx/secret.go` içindeki `Secret` tipi (`LogValue()`, `String()`, `GoString()`) her zaman `***` döndürür; TC Kimlik No, şifre, çerez (`JSESSIONID` vb.) ve `Authorization` başlıkları düz metin yazılmaz.
   - Ek koruma olarak log süzgeci, 11 haneli Türk T.C. Kimlik No algoritmasını (10. ve 11. hane mod-10/mod-11 sağlama toplamı) doğrulayarak eşleşen sayıları maskeler; böylece zaman damgaları veya diğer 11 haneli sayılarda yanlış pozitif oluşmaz.
   - `README.md` içinde açık bir **KVKK Aydınlatma / Veri İşleme Notu** (kimlik bilgilerinin yalnızca yerel `.env`'de saklandığı, üçüncü taraflara aktarılmadığı ve logların nasıl anonimleştirildiği) yer alır.
4. **`gsbwifi-alive logs --export [--redact-level standard|strict] [--out <dosya>] [--yes]`:**
   - Son log dosyalarını, OS/sürüm bilgisini ve maskelenmiş config özetini toplar.
   - Wi-Fi SSID, BSSID/MAC adresleri, yerel/dış IP adresleri, kullanıcı adı ve hostname değerlerini anonimleştirir:
     - `standard`: **Dışa aktarım başına rastgele üretilen bir tuz (*per-export random salt*)** ile deterministik kısa karma (`[redacted:7f3a]`) — tek bir destek paketinde korelasyon korunur, farklı dışa aktarımlar arasında eşleştirme veya kaba kuvvet tahmini yapılamaz.
     - `strict`: `***`.
   - Dosyaya yazmadan önce anonimleştirilmiş özet ve örnek satırlar önizleme olarak gösterilir ve onay istenir (`--yes` verilmediyse).

---

## 7. Cross-Platform Derleme ve Gizli Veri Koruması

### 7.1. `.goreleaser.yaml` ve Release Süreci
- Hedefler (`CGO_ENABLED=0`):
  - `linux/amd64`, `linux/arm64`
  - `windows/amd64`
  - `darwin/amd64`, `darwin/arm64`
- Çıktılar: Her platform için tek binary arşivi + `checksums.txt` (`sha256`).
- **İmzasız Binary & OS Kısıt Notları (`README.md`):**
  - Binary'ler kod imzasız (*unsigned*) yayınlandığı için `windows` üzerinde **SmartScreen**, `darwin` (macOS) üzerinde **Gatekeeper** (`xattr -d com.apple.quarantine`) uyarısı çıkabileceği belgelenir.
  - Windows 11 (24H2+) ve macOS 14+ sürümlerinde konum izni olmadan SSID okunamasa bile, varsayılan `302 Location` host eşleşmesi sayesinde uygulamanın ek izin gerekmeden çalıştığı açıklanır.
  - `plugin.yaml` `platforms` listesi yalnızca fiilen test edilmiş `GOOS` adlarını içerir (başlangıçta `[linux]`).

### 7.2. Pre-Commit Kancası (`.githooks/pre-commit`) ve CI `gitleaks`
- `.githooks/pre-commit` (`git config core.hooksPath .githooks`) ve GitHub Actions `gitleaks` adımı birlikte çalışır:
  - `.env` veya `*.log` dosyalarının stage edilmesini engeller.
  - Stage edilmiş diff içinde 11 haneli Türk T.C. Kimlik No **checksum doğrulamasından geçen** numaraları (zaman damgalarında yanlış pozitif üretmeden), kişisel mutlak yerel yolları, `BEGIN PRIVATE KEY` / token / çerez kalıplarını tarar ve eşleşme varsa commit'i reddeder.

---

## 8. Aşamalı Uygulama & Test Planı

### Faz 0: Temiz Repo Kurulumu ve Güvenlik Temeli
- [ ] `GSBwifi-alive` kökünde sıfır geçmişli `git init` ve `go mod init github.com/Mefamex/GSBwifi-alive`.
- [ ] `.gitignore`, `.env.example`, `config.example.yaml`, `LICENSE` (MIT) ve `.githooks/pre-commit` (TC Kimlik checksum doğrulaması dahil) dosyasının oluşturulup test edilmesi.
- [ ] `Makefile` (`test`, `lint`, `build`) hazırlanması.

### Faz 1: Çekirdek Altyapı (`config`, `logx`, `netinfo`)
- [ ] `internal/config`: OS path çözümleme (`paths.go`), **yalnızca `config_dir/.env`** yükleme (CWD yasak), `config.yaml` okuma, `GSBWIFI_*` env override ve doğrulama kuralları.
- [ ] `internal/logx`: `Secret` tipi, TC Kimlik checksum filtresi, RFC3339 `slog` handler, boyut rotasyonu (`rotate.go`).
- [ ] `internal/netinfo`: İsteğe bağlı `SSIDProvider` arayüzü ve `linux` (`nmcli` / `iwgetid`), `windows`, `darwin` adaptörleri.
- **Testler:** Config öncelik sırası, CWD'deki `.env`'nin yok sayılması, placeholder reddi, `CHECK_INTERVAL < 5` hatası, `Secret` ve TC checksum maskeleme testleri.

### Faz 2: Portal İstemcisi ve Evil Twin Güvenlik Testleri (`internal/portal`)
- [ ] `CheckRedirect` engelli, TLS doğrulaması kilitli (`InsecureSkipVerify: false`) HTTP istemcisi ve `CheckInternet` (`302 Location` host = `login_url` host eşleşmesi).
- [ ] `Login()` ve `Logout()` (yalnızca HTTPS, host-dışı redirect yasağı, sabit sınıflandırılmış `last_error`, CAPTCHA tespiti, yanıt gövdesinin loglanmaması).
- **Testler (`net/http/httptest` sahte portal sunucusu):**
  - `204 No Content` → `connected`.
  - `302 Found` (`Location` host = `login_url` host) → `portal_login_needed`.
  - `302 Found` (farklı host'a yönlendirme) → portal eşleşmesi reddedilir.
  - `Login` → `http://` (HTTPS dışı) `login_url` reddedilir.
  - `Login` → host-dışı yönlendirme takip edilmez ve kimlik gönderilmez.
  - `Login` → `302` + `Location` veya `200` + `success_text` başarı senaryosu.
  - `Login` → hatalı şifre (`invalid_credentials`), CAPTCHA (`captcha_required`), timeout (`timeout`).
  - `Logout` → `200`/`302` başarı ve ağ hatası senaryosu.

### Faz 3: Daemon, CLI, Log Export ve `NerveDispatch` / `wifiSentinel` Sözleşmesi
- [ ] `internal/daemon`: `ensureLoggedIn`, `signal.NotifyContext` ile zarif kapanma, runtime `state.json` güncellemesi.
- [ ] `internal/logx/export.go`: `logs --export [--redact-level standard|strict]` (export-başına rastgele tuzlu deterministik karma, etkileşimli önizleme).
- [ ] `internal/plugin` & `cmd/gsbwifi-alive`: Birincil alt komutlar (`run`, `once`, `status`, `logout`, `check`, `paths`, `logs`) ve eski alias bayraklar (`--daemon`, `--once`, `--status`, `--logout`).
- [ ] Kök dizinde `plugin.yaml` (`schema_version: 1`, `GOOS` platform adları, `username_field`/`password_field`/`success_text` şeması).
- **Testler:** `paths --json` ve `status --json` (`wifiSentinel` ortak çekirdek + kanonik küçük harf `state` değerleri) şema doğrulama testleri, `logs --export` per-export salt ve strict testleri, daemon döngüsü entegrasyon testi.

### Faz 4: Cross-Platform Derleme, Dokümantasyon ve Son Doğrulama
- [ ] `.goreleaser.yaml` ve `.github/workflows/ci.yml` (`lint`, `go test -race ./...`, `CGO_ENABLED=0` build matrisi, `gitleaks`).
- [ ] `README.md` (kurulum, `config_dir/.env` kullanımı, Windows `icacls` `0600` eşdeğeri, `config.ini` tek seferlik geçiş notu, KVKK bildirimi, imzasız binary / OS konum izni notu, CAPTCHA politikası).
- [ ] Yerel `linux` ortamında `NerveDispatch` eklenti yükleme/aksiyon testi, `wifiSentinel` `portal_helper_status_cmd` uyumluluk kontrolü ve canlı GSBWIFI smoke testi.
- [ ] Geçici `_BRIEF.md` dosyasının temizlenmesi ve ilk temiz commit'in atılması.
