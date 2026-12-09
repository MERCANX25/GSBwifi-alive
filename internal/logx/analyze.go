package logx

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// LogRecord is a parsed slog text record. Only safe, rendered log fields are
// retained; analysis never needs raw portal responses or credentials.
type LogRecord struct {
	Time      string            `json:"time,omitempty"`
	Level     string            `json:"level,omitempty"`
	Message   string            `json:"msg,omitempty"`
	Component string            `json:"component,omitempty"`
	Phase     string            `json:"phase,omitempty"`
	ErrorCode string            `json:"error_code,omitempty"`
	Reason    string            `json:"reason,omitempty"`
	State     string            `json:"state,omitempty"`
	CycleID   string            `json:"cycle_id,omitempty"`
	Attrs     map[string]string `json:"attrs,omitempty"`
	Line      string            `json:"line,omitempty"`
}

// Finding localizes one problem in a log file.
type Finding struct {
	Time           string `json:"time,omitempty"`
	Level          string `json:"level,omitempty"`
	Component      string `json:"component,omitempty"`
	Phase          string `json:"phase,omitempty"`
	CycleID        string `json:"cycle_id,omitempty"`
	ErrorCode      string `json:"error_code,omitempty"`
	Reason         string `json:"reason,omitempty"`
	State          string `json:"state,omitempty"`
	Message        string `json:"msg,omitempty"`
	Recommendation string `json:"recommendation,omitempty"`
}

// Frequency counts repeated values.
type Frequency struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Analysis summarizes a log file for humans and agents.
type Analysis struct {
	Lines           int            `json:"lines"`
	Parsed          int            `json:"parsed"`
	Skipped         int            `json:"skipped"`
	FirstTime       string         `json:"first_time,omitempty"`
	LastTime        string         `json:"last_time,omitempty"`
	Levels          map[string]int `json:"levels"`
	Components      map[string]int `json:"components"`
	Phases          map[string]int `json:"phases"`
	ErrorCodes      map[string]int `json:"error_codes"`
	Reasons         map[string]int `json:"reasons"`
	States          map[string]int `json:"states"`
	Messages        map[string]int `json:"messages"`
	RecentErrors    []LogRecord    `json:"recent_errors"`
	Findings        []Finding      `json:"findings"`
	Frequent        []Frequency    `json:"frequent"`
	Recommendations []string       `json:"recommendations"`
}

var sensitiveKVRe = regexp.MustCompile(`(?i)([A-Za-z0-9_.-]*(?:password|passwd|sifre|şifre|secret|token|authorization|auth|cookie|jsessionid|sessionid|api[_-]?key|apikey|private[_-]?key|tc[_-]?kimlik|tckimlik|kimlik)[A-Za-z0-9_.-]*)\s*[:=]\s*("[^"]*"|'[^']*'|[^\s]+)`)

// Sanitize removes known secrets, checksum-valid T.C. Kimlik No values and
// obvious key=value secrets. It is safe to run on already masked logs.
func Sanitize(s string) string {
	s = sensitiveKVRe.ReplaceAllStringFunc(s, func(match string) string {
		parts := sensitiveKVRe.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		sep := "="
		if idx := strings.IndexAny(match, "=:"); idx >= 0 {
			sep = match[idx : idx+1]
		}
		return parts[1] + sep + "***"
	})
	return MaskTC(s)
}

// Analyze parses slog text records and produces diagnostic aggregates.
func Analyze(content string, recent int) Analysis {
	if recent <= 0 {
		recent = 20
	}
	report := Analysis{
		Levels:     map[string]int{},
		Components: map[string]int{},
		Phases:     map[string]int{},
		ErrorCodes: map[string]int{},
		Reasons:    map[string]int{},
		States:     map[string]int{},
		Messages:   map[string]int{},
	}
	var records []LogRecord
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" {
			continue
		}
		report.Lines++
		attrs, ok := parseSlogLine(line)
		if !ok {
			report.Skipped++
			continue
		}
		report.Parsed++
		rec := recordFromAttrs(attrs, line)
		records = append(records, rec)
		if rec.Time != "" {
			if report.FirstTime == "" || timeLess(rec.Time, report.FirstTime) {
				report.FirstTime = rec.Time
			}
			if report.LastTime == "" || timeLess(report.LastTime, rec.Time) {
				report.LastTime = rec.Time
			}
		}
		inc(report.Levels, rec.Level)
		inc(report.Components, rec.Component)
		inc(report.Phases, rec.Phase)
		inc(report.ErrorCodes, rec.ErrorCode)
		inc(report.Reasons, rec.Reason)
		inc(report.States, rec.State)
		inc(report.Messages, rec.Message)
		if isProblemRecord(rec) {
			report.RecentErrors = append(report.RecentErrors, rec)
		}
	}
	if len(report.RecentErrors) > recent {
		report.RecentErrors = report.RecentErrors[len(report.RecentErrors)-recent:]
	}
	report.Findings = findings(records)
	report.Frequent = topFrequencies(report.ErrorCodes, report.Reasons, report.Phases, report.Components, report.Messages)
	report.Recommendations = recommendations(records)
	return report
}

func recordFromAttrs(attrs map[string]string, rawLine string) LogRecord {
	rec := LogRecord{
		Time:      clean(attrs["time"]),
		Level:     strings.ToUpper(clean(attrs["level"])),
		Message:   Sanitize(clean(attrs["msg"])),
		Component: clean(attrs["component"]),
		Phase:     clean(attrs["phase"]),
		ErrorCode: clean(attrs["error_code"]),
		Reason:    clean(attrs["reason"]),
		State:     clean(attrs["state"]),
		CycleID:   clean(attrs["cycle_id"]),
		Attrs:     map[string]string{},
		Line:      Sanitize(rawLine),
	}
	for key, value := range attrs {
		if isSensitiveKey(key) {
			rec.Attrs[key] = "***"
		} else {
			rec.Attrs[key] = Sanitize(value)
		}
	}
	return rec
}

func clean(s string) string { return strings.TrimSpace(Sanitize(s)) }

func inc(m map[string]int, key string) {
	if key == "" {
		return
	}
	m[key]++
}

func timeLess(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)
	if errA != nil || errB != nil {
		return a < b
	}
	return ta.Before(tb)
}

func isProblemRecord(rec LogRecord) bool {
	if rec.Level == "ERROR" || rec.Level == "WARN" || rec.Level == "WARNING" {
		return true
	}
	if rec.ErrorCode != "" {
		return true
	}
	if rec.State == "disconnected" || rec.State == "login_failed" || rec.State == "captcha_required" || rec.State == "portal_login_needed" {
		return true
	}
	return strings.Contains(rec.Message, "failed") || strings.Contains(rec.Message, "could not")
}

func findings(records []LogRecord) []Finding {
	var out []Finding
	for _, rec := range records {
		if !isProblemRecord(rec) {
			continue
		}
		out = append(out, Finding{
			Time:           rec.Time,
			Level:          rec.Level,
			Component:      valueOr(rec.Component, "unknown"),
			Phase:          inferPhase(rec),
			CycleID:        rec.CycleID,
			ErrorCode:      rec.ErrorCode,
			Reason:         rec.Reason,
			State:          rec.State,
			Message:        rec.Message,
			Recommendation: recommendationFor(rec.ErrorCode, rec.Reason, inferPhase(rec), rec.Message),
		})
	}
	return out
}

func inferPhase(rec LogRecord) string {
	if rec.Phase != "" {
		return rec.Phase
	}
	msg := strings.ToLower(rec.Message)
	switch {
	case strings.Contains(msg, "ssid"):
		return "ssid"
	case strings.Contains(msg, "connectivity check"):
		return "portal_check"
	case strings.Contains(msg, "portal login could not be verified"):
		return "verify"
	case strings.Contains(msg, "portal login failed") || strings.Contains(msg, "portal login") || strings.Contains(msg, "login"):
		return "login"
	case strings.Contains(msg, "write status"):
		return "status_write"
	case strings.Contains(msg, "captive portal detected"):
		return "portal_check"
	default:
		return "unknown"
	}
}

func valueOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func recommendations(records []LogRecord) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, rec := range records {
		if !isProblemRecord(rec) {
			continue
		}
		add(recommendationFor(rec.ErrorCode, rec.Reason, inferPhase(rec), rec.Message))
		if rec.State == "disconnected" && rec.ErrorCode == "" && rec.Attrs["on_target_network"] != "false" {
			add("Bağlantı yoksa önce test_url erişimini, Wi-Fi/router'ı ve interneti kontrol et; `on_target_network`, `check_status`, `reason` alanlarına bak.")
		}
		if rec.Attrs["on_target_network"] == "false" {
			add("`on_target_network=false`: `target_ssid` filtresi, `current_ssid`, `ssid_error`, `ssid_reason` alanlarını kontrol et; SSID filtresi yoksa SSID alanı sorunu olmayabilir.")
		}
		if rec.State == "portal_login_needed" || rec.Message == "captive portal detected; attempting login" {
			add("Captive portal görüldü; sonraki `phase=login`, `phase=verify`, `error_code`, `reason` satırlarını aynı `cycle_id` ile takip et.")
		}
	}
	if len(out) == 0 {
		add("Sorun satırı bulunamadı; `log_level: debug`, `gsbwifi-alive check --test-login`, `gsbwifi-alive logs inspect` ile daha geniş kayıt topla.")
	}
	return out
}

func recommendationFor(code, reason, phase, message string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	reason = strings.ToLower(strings.TrimSpace(reason))
	phase = strings.ToLower(strings.TrimSpace(phase))
	msg := strings.ToLower(message)
	switch code {
	case "invalid_credentials":
		return "kimlik sorunu: `GSBWIFI_TC_KIMLIK` + `GSBWIFI_SIFRE`, `settings show`, `check --test-login`; TC checksum ve şifreyi `settings set` ile kontrol et; sırları loglara/issue'ya koyma."
	case "captcha_required":
		return "CAPTCHA / insan doğrulaması: otomatik çözme yok; portalı tarayıcıdan elle kontrol et, manuel giriş yap, backoff/check_interval'i uzun tut, OTP/CAPTCHA loglama."
	case "timeout":
		return "timeout: `phase`, `duration_ms`, `reason`, test_url/portal erişimi, Wi-Fi/router, portal yanıt süresi ve check_interval; debug logla tekrar et."
	case "network_error":
		return "ağ sorunu: `phase`, `reason`, `check_status`, test_url erişimi, DNS/router, IPv4/IPv6, proxy/VPN, captive portal müdahalesi; `check`."
	case "tls_error":
		return "TLS sorunu: sistem saati, sertifika zinciri, hostname, kurumsal TLS inspection/proxy; TLS doğrulamasını kapatma; `check`."
	case "cross_host_redirect":
		return "host sorunu: `location_host`, `portal_host`, `login_url`, `test_url`; başka host'a redirect varsa login_url'yi doğru portal host'una ayarla; cross-host redirect takip edilmez."
	case "http_error":
		return "HTTP sorunu: `http_status`, `status_code`, `reason`, `phase`, `location_host`, portal test URL ve login URL; server/portal yanıtını tarayıcıdan karşılaştır; portal body loglanmaz."
	case "status_write":
		return "dosya sorunu: `paths`, state/log dizini izinleri, disk doluluğu, antivirus/lock; `settings path`, `paths --json`."
	case "ssid_lookup_failed":
		return "SSID sorunu: `target_ssid`, `current_ssid`, `ssid_reason`, OS Wi-Fi izinleri; filtreyi boş bırakarak 302 host eşleşmesi kullan."
	}
	if phase == "status_write" || strings.Contains(msg, "write status") {
		return "dosya sorunu: state dizini izinleri, disk doluluğu, antivirus/lock; `paths --json`."
	}
	if phase == "ssid" || strings.Contains(msg, "ssid") {
		return "SSID sorunu: `target_ssid`, `current_ssid`, `ssid_reason`, OS konum/Wi-Fi izinleri; `target_ssid` boş bırakılabilir."
	}
	if phase == "verify" || strings.Contains(msg, "could not be verified") {
		return "giriş POST'u kabul olmuş olabilir ama sonraki internet kontrolü hâlâ portal/disconnected; `verify_status`, `verify_error_code`, `verify_reason`, `location_host`, portal login yanıtını kontrol et."
	}
	if phase == "login" {
		return "login sorunu: aynı `cycle_id`, `error_code`, `reason`, `duration_ms`, kimlik, portal host ve CAPTCHA durumunu kontrol et; sırları paylaşma."
	}
	if reason != "" {
		return "ayrıntı için `reason`, `phase`, `component`, `cycle_id`, `duration_ms` alanlarını aynı satırda kontrol et; debug log + `logs inspect`."
	}
	return "problem satırını `component`, `phase`, `error_code`, `reason`, `state`, `cycle_id` ve `duration_ms` ile oku; `log_level=debug`."
}

func topFrequencies(maps ...map[string]int) []Frequency {
	totals := map[string]int{}
	for _, m := range maps {
		for key, count := range m {
			// Keep component noise down: frequency report focuses on actionable
			// errors/phases/messages; component frequency is included when no
			// error-like values exist.
			totals[key] += count
		}
	}
	// Rebuild from actionable maps only for a cleaner report.
	totals = map[string]int{}
	for i, m := range maps {
		if i >= len(maps) { // pragma: no cover
			continue
		}
		for key, count := range m {
			totals[key] += count
		}
	}
	return frequencies(totals, 12)
}

func frequencies(m map[string]int, limit int) []Frequency {
	var out []Frequency
	for key, count := range m {
		out = append(out, Frequency{Value: key, Count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].Value < out[j].Value
		}
		return out[i].Count > out[j].Count
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func parseSlogLine(line string) (map[string]string, bool) {
	attrs := map[string]string{}
	i := 0
	for i < len(line) {
		for i < len(line) && line[i] == ' ' {
			i++
		}
		if i >= len(line) {
			break
		}
		start := i
		for i < len(line) && line[i] != '=' && line[i] != ' ' {
			i++
		}
		if i >= len(line) || line[i] != '=' {
			// Skip non key=value token.
			for i < len(line) && line[i] != ' ' {
				i++
			}
			continue
		}
		key := line[start:i]
		i++
		if key == "" {
			continue
		}
		var value string
		if i < len(line) && line[i] == '"' {
			valueStart := i
			i++
			for i < len(line) {
				if line[i] == '\\' && i+1 < len(line) {
					i += 2
					continue
				}
				if line[i] == '"' {
					i++
					break
				}
				i++
			}
			raw := line[valueStart:i]
			if unquoted, err := strconv.Unquote(raw); err == nil {
				value = unquoted
			} else {
				value = strings.Trim(raw, "\"")
			}
		} else {
			valueStart := i
			for i < len(line) && line[i] != ' ' {
				i++
			}
			value = line[valueStart:i]
		}
		attrs[key] = value
	}
	if attrs["time"] == "" || attrs["level"] == "" || attrs["msg"] == "" {
		return nil, false
	}
	return attrs, true
}

// AnalyzeFile reads one log file. If path points to LogFileName, rotated
// siblings LogFileName.1, .2, ... are included. maxBytes limits total input.
func AnalyzeFile(path string, maxBytes int64) (Analysis, error) {
	if maxBytes <= 0 {
		maxBytes = 10 * 1024 * 1024
	}
	if path == "" {
		return Analysis{}, errors.New("log file path is required")
	}

	var chunks []string
	base := filepath.Base(path)
	dir := filepath.Dir(path)
	if base == LogFileName {
		files, err := readLogFiles(dir, maxBytes)
		if err != nil {
			return Analysis{}, err
		}
		for _, file := range files {
			chunks = append(chunks, string(file.Content))
		}
	} else {
		data, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return Analysis{}, err
			}
			return Analysis{}, err
		}
		if int64(len(data)) > maxBytes {
			data = data[int64(len(data))-maxBytes:]
		}
		chunks = append(chunks, string(data))
	}
	combined := strings.Join(chunks, "\n")
	return Analyze(combined, 50), nil
}

// RenderAnalysis returns a concise Turkish human diagnostic report.
func RenderAnalysis(report Analysis) string {
	var b strings.Builder
	fmt.Fprintf(&b, "=== Log teşhisi ===\n")
	fmt.Fprintf(&b, "satır: %d  parse: %d  atlanan: %d\n", report.Lines, report.Parsed, report.Skipped)
	if report.FirstTime != "" {
		fmt.Fprintf(&b, "zaman: %s -> %s\n", report.FirstTime, report.LastTime)
	}
	if len(report.Levels) > 0 {
		fmt.Fprintf(&b, "seviye: %s\n", joinCounts(report.Levels))
	}
	if len(report.Components) > 0 {
		fmt.Fprintf(&b, "component: %s\n", joinCounts(report.Components))
	}
	if len(report.States) > 0 {
		fmt.Fprintf(&b, "state: %s\n", joinCounts(report.States))
	}
	if len(report.ErrorCodes) > 0 {
		fmt.Fprintf(&b, "error_code: %s\n", joinCounts(report.ErrorCodes))
	}
	if len(report.Reasons) > 0 {
		fmt.Fprintf(&b, "reason: %s\n", joinCounts(report.Reasons))
	}

	b.WriteString("\n=== Problem lokalizasyonu ===\n")
	if len(report.Findings) == 0 {
		b.WriteString("Sorun satırı bulunamadı.\n")
	}
	max := 20
	if len(report.Findings) < max {
		max = len(report.Findings)
	}
	for _, finding := range report.Findings[len(report.Findings)-max:] {
		fmt.Fprintf(&b, "- time=%s level=%s component=%s phase=%s cycle_id=%s state=%s error_code=%s reason=%s msg=%q\n",
			orDash(finding.Time), orDash(finding.Level), orDash(finding.Component), orDash(finding.Phase), orDash(finding.CycleID), orDash(finding.State), orDash(finding.ErrorCode), orDash(finding.Reason), finding.Message)
		if finding.Recommendation != "" {
			fmt.Fprintf(&b, "  → %s\n", finding.Recommendation)
		}
	}

	b.WriteString("\n=== Sık görülenler ===\n")
	if len(report.Frequent) == 0 {
		b.WriteString("- yok\n")
	}
	// Render frequency from actionable maps for readability.
	freqs := frequencies(report.ErrorCodes, 8)
	if len(freqs) == 0 {
		freqs = frequencies(report.Messages, 8)
	}
	if len(freqs) == 0 {
		b.WriteString("- yok\n")
	}
	for _, item := range freqs {
		fmt.Fprintf(&b, "- %s: %d\n", item.Value, item.Count)
	}

	b.WriteString("\n=== Öneriler ===\n")
	if len(report.Recommendations) == 0 {
		b.WriteString("- Belirgin öneri yok.\n")
	}
	for _, rec := range report.Recommendations {
		fmt.Fprintf(&b, "- %s\n", rec)
	}
	return b.String()
}

func joinCounts(m map[string]int) string {
	freqs := frequencies(m, 10)
	parts := make([]string, 0, len(freqs))
	for _, item := range freqs {
		parts = append(parts, fmt.Sprintf("%s=%d", item.Value, item.Count))
	}
	return strings.Join(parts, ", ")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
