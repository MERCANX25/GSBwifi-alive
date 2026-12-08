package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/logx"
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

Alt komutlar:
  init   config.yaml şablonunu config dizinine oluşturur (düzenlenebilir)
  set    TC Kimlik No ve şifreyi config_dir/.env dosyasına kaydeder
  show   Yapılandırma durumunu gösterir (sırlar maskelenir)
  path   config ve .env yollarını gösterir

Örnekler:
  gsbwifi-alive config init                 # config.yaml oluştur
  gsbwifi-alive config set                  # TC/şifre sorar ve kaydeder
  gsbwifi-alive config show
  gsbwifi-alive config path

Not:
  Kimlik bilgileri yalnızca config dizinindeki .env dosyasına yazılır.
  Çalışma dizinindeki .env asla okunmaz/yazılmaz.
  Diğer ayarlar (check_interval, log_level vb.) config.yaml içindedir.
  Hızlı görüntüleme: gsbwifi-alive settings`)
}

func cmdConfigPath(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("config path", stderr)
	configPath := addConfigFlag(fs)
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	fmt.Fprintf(stdout, "config_file  %s\n", paths.ConfigFile)
	fmt.Fprintf(stdout, "env_file     %s\n", paths.EnvFile)
	fmt.Fprintf(stdout, "config_dir   %s\n", paths.ConfigDir)
	return exitOK
}

func cmdConfigShow(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("config show", stderr)
	configPath := addConfigFlag(fs)
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}
	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	cfg, loadErr := config.Load(config.LoadOptions{ConfigFile: *configPath})
	if loadErr != nil {
		fmt.Fprintf(stderr, "uyarı: yapılandırma okunamadı: %v\n", loadErr)
		cfg = config.Defaults()
		cfg.Paths = paths
	}
	fmt.Fprintf(stdout, "config_file  %s (%s)\n", paths.ConfigFile, existsLabel(paths.ConfigFile))
	fmt.Fprintf(stdout, "env_file     %s (%s)\n", paths.EnvFile, existsLabel(paths.EnvFile))
	fmt.Fprintf(stdout, "tc_kimlik    %s\n", maskedCredential(cfg.Credentials.TCKimlik))
	fmt.Fprintf(stdout, "sifre        %s\n", maskedCredential(cfg.Credentials.Sifre))
	fmt.Fprintf(stdout, "log_level    %s\n", valueOrDefault(cfg.LogLevel, "info"))
	fmt.Fprintf(stdout, "check_interval %ds\n", int(cfg.CheckInterval.Seconds()))
	if cfg.TargetSSID != "" {
		fmt.Fprintf(stdout, "target_ssid  %s\n", cfg.TargetSSID)
	} else {
		fmt.Fprintf(stdout, "target_ssid  (filtre yok)\n")
	}
	fmt.Fprintf(stdout, "login_url    %s\n", cfg.Portal.LoginURL)
	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(stdout, "durum        eksik/geçersiz\n")
		fmt.Fprintf(stdout, "neden        %s\n", firstLine(err.Error()))
		return exitError
	}
	fmt.Fprintf(stdout, "durum        hazır\n")
	return exitOK
}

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
			fmt.Fprintln(stdout, "üzerine yazmak için: gsbwifi-alive config init --force")
			return exitOK
		}
	}
	content := defaultConfigYAML()
	if err := os.WriteFile(paths.ConfigFile, []byte(content), 0o600); err != nil {
		fmt.Fprintf(stderr, "config.yaml yazılamadı: %v\n", err)
		return exitError
	}
	fmt.Fprintf(stdout, "oluşturuldu: %s\n", paths.ConfigFile)
	fmt.Fprintln(stdout, "düzenleyip kaydedin; sonra: gsbwifi-alive config show")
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

func cmdConfigSetCredentials(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("config set", stderr)
	configPath := addConfigFlag(fs)
	tc := fs.String("tc", "", "T.C. Kimlik No (11 hane)")
	password := fs.String("password", "", "GSBWIFI şifresi")
	fs.StringVar(password, "sifre", "", "GSBWIFI şifresi (alias)")
	passwordStdin := fs.Bool("password-stdin", false, "şifreyi stdin'den tek satır olarak oku")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}

	existing := map[string]string{}
	if data, readErr := os.ReadFile(paths.EnvFile); readErr == nil {
		existing = parseDotEnvMap(string(data))
	} else if !errors.Is(readErr, os.ErrNotExist) {
		fmt.Fprintf(stderr, ".env okunamadı: %v\n", readErr)
		return exitError
	}

	tcValue := strings.TrimSpace(*tc)
	passValue := *password

	interactive := tcValue == "" && passValue == "" && !*passwordStdin
	reader := bufio.NewReader(os.Stdin)

	if *passwordStdin {
		b, readErr := io.ReadAll(os.Stdin)
		if readErr != nil {
			fmt.Fprintf(stderr, "stdin okunamadı: %v\n", readErr)
			return exitError
		}
		passValue = strings.TrimRight(string(b), "\r\n")
	}

	if tcValue == "" {
		if !interactive {
			tcValue = existing["GSBWIFI_TC_KIMLIK"]
		} else {
			fmt.Fprint(stdout, "T.C. Kimlik No: ")
			line, _ := reader.ReadString('\n')
			tcValue = strings.TrimSpace(line)
		}
	}
	if passValue == "" && !*passwordStdin {
		if !interactive {
			passValue = existing["GSBWIFI_SIFRE"]
		} else {
			fmt.Fprint(stdout, "GSB WiFi şifresi: ")
			line, _ := reader.ReadString('\n')
			passValue = strings.TrimRight(line, "\r\n")
		}
	}

	if strings.TrimSpace(tcValue) == "" || strings.TrimSpace(passValue) == "" {
		fmt.Fprintln(stderr, "hem TC Kimlik No hem şifre gerekli")
		return exitError
	}
	if !logx.ValidTC(tcValue) {
		fmt.Fprintln(stderr, "geçersiz TC Kimlik No (11 hane ve checksum doğrulanmalı)")
		return exitError
	}
	if config.IsPlaceholderSecret(passValue) || len(strings.TrimSpace(passValue)) < 1 {
		fmt.Fprintln(stderr, "şifre boş veya placeholder olamaz")
		return exitError
	}

	if err := os.MkdirAll(paths.ConfigDir, 0o700); err != nil {
		fmt.Fprintf(stderr, "config dizini oluşturulamadı: %v\n", err)
		return exitError
	}

	updates := map[string]string{
		"GSBWIFI_TC_KIMLIK": tcValue,
		"GSBWIFI_SIFRE":     passValue,
	}
	var original string
	if b, err := os.ReadFile(paths.EnvFile); err == nil {
		original = string(b)
	}
	content := upsertDotEnv(original, updates)
	if err := writeFile0600(paths.EnvFile, []byte(content)); err != nil {
		fmt.Fprintf(stderr, ".env yazılamadı: %v\n", err)
		return exitError
	}

	fmt.Fprintf(stdout, "kaydedildi: %s\n", paths.EnvFile)
	fmt.Fprintf(stdout, "tc_kimlik: %s\n", maskedCredential(tcValue))
	fmt.Fprintln(stdout, "şifre: *** (ayarlı)")
	fmt.Fprintln(stdout, "sonraki adım: gsbwifi-alive once")
	return exitOK
}

func maskedCredential(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "(ayarlı değil)"
	}
	return "*** (ayarlı)"
}

func valueOrDefault(value, def string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return def
	}
	return value
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func parseDotEnvMap(content string) map[string]string {
	values := map[string]string{}
	content = strings.TrimPrefix(content, "\uFEFF")
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		values[key] = parseDotEnvValueLoose(strings.TrimSpace(value))
	}
	return values
}

func parseDotEnvValueLoose(value string) string {
	if len(value) >= 2 {
		if strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"") {
			unquoted := value[1 : len(value)-1]
			replacer := strings.NewReplacer(`\n`, "\n", `\r`, "\r", `\t`, "\t", `\"`, "\"", `\\`, `\\`)
			return replacer.Replace(unquoted)
		}
		if strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") {
			return value[1 : len(value)-1]
		}
	}
	return value
}

func upsertDotEnv(original string, updates map[string]string) string {
	if strings.TrimSpace(original) == "" {
		var b strings.Builder
		b.WriteString("# GSBWIFI kimlik bilgileri (gsbwifi-alive tarafından yönetilir)\n")
		b.WriteString("# Bu dosya gizlidir; paylaşmayın. İzin: 0600\n\n")
		b.WriteString("GSBWIFI_TC_KIMLIK=" + quoteDotEnvValue(updates["GSBWIFI_TC_KIMLIK"]) + "\n")
		b.WriteString("GSBWIFI_SIFRE=" + quoteDotEnvValue(updates["GSBWIFI_SIFRE"]) + "\n")
		return b.String()
	}

	lines := strings.Split(strings.ReplaceAll(original, "\r\n", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	seen := map[string]bool{}
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		candidate := strings.TrimPrefix(trimmed, "export ")
		key, _, ok := strings.Cut(candidate, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if newValue, exists := updates[key]; exists {
			lines[i] = key + "=" + quoteDotEnvValue(newValue)
			seen[key] = true
		}
	}
	for _, key := range []string{"GSBWIFI_TC_KIMLIK", "GSBWIFI_SIFRE"} {
		if seen[key] {
			continue
		}
		lines = append(lines, key+"="+quoteDotEnvValue(updates[key]))
	}
	return strings.Join(lines, "\n") + "\n"
}

func quoteDotEnvValue(v string) string {
	if v == "" {
		return ""
	}
	needsQuote := strings.ContainsAny(v, " #\t\r\n\"'\\")
	if strings.TrimSpace(v) != v {
		needsQuote = true
	}
	if !needsQuote {
		return v
	}
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return "\"" + replacer.Replace(v) + "\""
}

func writeFile0600(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".env.tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(path)
		if err2 := os.Rename(tmpName, path); err2 != nil {
			_ = os.Remove(tmpName)
			return err
		}
	}
	_ = os.Chmod(path, 0o600)
	return nil
}
