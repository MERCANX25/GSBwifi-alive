package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/fsutil"
	"github.com/Mefamex/GSBwifi-alive/internal/logx"
)

func cmdConfigSetCredentials(args []string, stdout, stderr io.Writer) int {
	return setCredentials(args, os.Stdin, stdout, stderr)
}

func setCredentials(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	fs := newFlagSet("settings set", stderr)
	configPath := addConfigFlag(fs)
	tc := fs.String("tc", "", "T.C. Kimlik No (11 hane)")
	fs.StringVar(tc, "tc-kimlik", "", "T.C. Kimlik No (eski takma ad)")
	fs.StringVar(tc, "kimlik", "", "T.C. Kimlik No (eski takma ad)")
	password := fs.String("password", "", "GSBWIFI şifresi")
	fs.StringVar(password, "sifre", "", "GSBWIFI şifresi (eski takma ad)")
	passwordStdin := fs.Bool("password-stdin", false, "şifreyi stdin'den tek satır olarak oku")
	if err := fs.Parse(args); err != nil {
		return flagExit(err)
	}

	paths, err := resolvePaths(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	warnWindowsConfigACL(stderr, paths)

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

	if *passwordStdin {
		line, readErr := bufio.NewReader(stdin).ReadString('\n')
		if readErr != nil && line == "" {
			fmt.Fprintf(stderr, "stdin okunamadı: %v\n", readErr)
			return exitError
		}
		passValue = strings.TrimRight(line, "\r\n")
	}

	if interactive {
		if !stdinIsTerminal() {
			fmt.Fprintln(stderr, "kimlik bilgileri eksik: bu komutu bir terminalde çalıştırın ya da --tc ve --password-stdin kullanın")
			return exitError
		}
		prompt := newPrompter(stdin, stdout)
		if tcValue == "" {
			value, promptErr := prompt.line("T.C. Kimlik No: ")
			if promptErr != nil {
				fmt.Fprintf(stderr, "TC Kimlik No okunamadı: %v\n", promptErr)
				return exitError
			}
			tcValue = strings.TrimSpace(value)
		}
		if passValue == "" {
			value, promptErr := prompt.secretConfirmed("GSB WiFi şifresi: ", "Şifre (tekrar): ")
			if promptErr != nil {
				fmt.Fprintf(stderr, "şifre okunamadı: %v\n", promptErr)
				return exitError
			}
			passValue = value
		}
	}

	if tcValue == "" {
		tcValue = existing["GSBWIFI_TC_KIMLIK"]
	}
	if passValue == "" && !*passwordStdin {
		passValue = existing["GSBWIFI_SIFRE"]
	}

	if strings.TrimSpace(tcValue) == "" || strings.TrimSpace(passValue) == "" {
		fmt.Fprintln(stderr, "hem TC Kimlik No hem şifre gerekli, ayarlamak için: gsbwifi-alive settings set")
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
	if err := fsutil.WriteFileAtomic(paths.EnvFile, []byte(content), 0o600); err != nil {
		fmt.Fprintf(stderr, ".env yazılamadı: %v\n", err)
		return exitError
	}

	fmt.Fprintf(stdout, "kaydedildi: %s\n", paths.EnvFile)
	fmt.Fprintf(stdout, "tc_kimlik: %s\n", maskedCredential(tcValue))
	fmt.Fprintln(stdout, "şifre: *** (ayarlı)")
	fmt.Fprintln(stdout, "sonraki adım: gsbwifi-alive once")
	return exitOK
}
