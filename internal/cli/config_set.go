package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Mefamex/GSBwifi-alive/internal/config"
	"github.com/Mefamex/GSBwifi-alive/internal/logx"
)

func cmdConfigSetCredentials(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("config set", stderr)
	configPath := addConfigFlag(fs)
	tc := fs.String("tc", "", "T.C. Kimlik No (11 hane)")
	fs.StringVar(tc, "tc-kimlik", "", "T.C. Kimlik No (alias)")
	fs.StringVar(tc, "kimlik", "", "T.C. Kimlik No (kısa alias)")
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
		line, readErr := reader.ReadString('\n')
		if readErr != nil && len(line) == 0 {
			fmt.Fprintf(stderr, "stdin okunamadı: %v\n", readErr)
			return exitError
		}
		passValue = strings.TrimRight(line, "\r\n")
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
