package cli

import (
	"os"
	"path/filepath"
	"strings"
)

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
	if err := renameReplace(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	_ = os.Chmod(path, 0o600)
	return nil
}
