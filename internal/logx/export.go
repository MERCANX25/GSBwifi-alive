package logx

import (
	"archive/zip"
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrNotConfirmed is returned when the user declines a support-bundle export.
var ErrNotConfirmed = errors.New("export cancelled")

// Redaction levels.
const (
	RedactStandard = "standard"
	RedactStrict   = "strict"
)

var (
	macRe   = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}:){5}[0-9a-f]{2}\b`)
	ipv4Re  = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	ipv6Re  = regexp.MustCompile(`(?:[0-9a-fA-F]{0,4}:){2,7}[0-9a-fA-F]{0,4}`)
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
)

// Literal is a known sensitive value (username, hostname, SSID, ...) that is
// replaced consistently inside one export.
type Literal struct {
	Kind  string
	Value string
}

// Redactor anonymises text. In standard mode, values are replaced with a
// short hash salted with a per-export random salt, so that correlations inside
// one support bundle are preserved but cannot be matched across exports. In
// strict mode everything is replaced with ***.
type Redactor struct {
	level    string
	salt     []byte
	secrets  []string
	literals []Literal
}

// NewRedactor creates a redactor with a fresh random salt.
func NewRedactor(level string, secrets []string) (*Redactor, error) {
	switch level {
	case "", RedactStandard:
		level = RedactStandard
	case RedactStrict:
	default:
		return nil, fmt.Errorf("unknown redact level %q (use %q or %q)", level, RedactStandard, RedactStrict)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate redaction salt: %w", err)
	}
	filtered := make([]string, 0, len(secrets))
	for _, secret := range secrets {
		if len(secret) >= 3 {
			filtered = append(filtered, secret)
		}
	}
	// Longest first so that overlapping literals are redacted as a whole.
	sort.SliceStable(filtered, func(i, j int) bool { return len(filtered[i]) > len(filtered[j]) })
	return &Redactor{level: level, salt: salt, secrets: filtered}, nil
}

// AddLiteral registers a known sensitive value.
func (r *Redactor) AddLiteral(kind, value string) {
	value = strings.TrimSpace(value)
	if len(value) < 2 {
		return
	}
	r.literals = append(r.literals, Literal{Kind: kind, Value: value})
	sort.SliceStable(r.literals, func(i, j int) bool {
		return len(r.literals[i].Value) > len(r.literals[j].Value)
	})
}

func (r *Redactor) token(kind, value string) string {
	if r.level == RedactStrict {
		return "***"
	}
	h := sha256.New()
	h.Write(r.salt)
	h.Write([]byte{0})
	h.Write([]byte(kind))
	h.Write([]byte{0})
	h.Write([]byte(value))
	sum := h.Sum(nil)
	return "[redacted:" + hex.EncodeToString(sum[:2]) + "]"
}

// Redact returns s with credentials, known literals, MAC addresses, IP
// addresses, e-mail addresses and T.C. Kimlik numbers anonymised.
func (r *Redactor) Redact(s string) string {
	for _, secret := range r.secrets {
		s = strings.ReplaceAll(s, secret, "***")
	}
	for _, literal := range r.literals {
		s = strings.ReplaceAll(s, literal.Value, r.token(literal.Kind, literal.Value))
	}
	s = macRe.ReplaceAllStringFunc(s, func(match string) string {
		return r.token("mac", strings.ToLower(match))
	})
	s = ipv4Re.ReplaceAllStringFunc(s, func(match string) string {
		if ip := net.ParseIP(match); ip == nil || ip.To4() == nil {
			return match
		}
		return r.token("ip", match)
	})
	s = ipv6Re.ReplaceAllStringFunc(s, func(match string) string {
		if net.ParseIP(match) == nil {
			return match
		}
		return r.token("ip", match)
	})
	s = emailRe.ReplaceAllStringFunc(s, func(match string) string {
		return r.token("email", strings.ToLower(match))
	})
	return MaskTC(s)
}

// ExportOptions configures Export.
type ExportOptions struct {
	LogDir   string
	OutPath  string
	Level    string
	Yes      bool
	MaxBytes int64
	Summary  string
	Secrets  []string
	Literals []Literal
	Stdin    io.Reader
	Stdout   io.Writer
	Now      func() time.Time
}

type logFile struct {
	Name    string
	Content []byte
}

// Export builds an anonymised support bundle (zip) from the recent logs and
// the supplied summary. Unless Yes is set, it prints a preview and asks for
// confirmation on Stdin/Stdout.
func Export(opts ExportOptions) (string, error) {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = 10 * 1024 * 1024
	}

	redactor, err := NewRedactor(opts.Level, opts.Secrets)
	if err != nil {
		return "", err
	}
	for _, literal := range opts.Literals {
		redactor.AddLiteral(literal.Kind, literal.Value)
	}

	files, err := readLogFiles(opts.LogDir, maxBytes)
	if err != nil {
		return "", err
	}

	var bundle strings.Builder
	fmt.Fprintf(&bundle, "gsbwifi-alive support bundle\n")
	fmt.Fprintf(&bundle, "exported_at: %s\n", now().Format(time.RFC3339))
	fmt.Fprintf(&bundle, "redact_level: %s\n\n", redactor.level)
	bundle.WriteString("--- summary ---\n")
	bundle.WriteString(strings.TrimSpace(opts.Summary))
	bundle.WriteString("\n\n")
	for _, file := range files {
		fmt.Fprintf(&bundle, "--- logs/%s ---\n", file.Name)
		bundle.Write(file.Content)
		if len(file.Content) > 0 && file.Content[len(file.Content)-1] != '\n' {
			bundle.WriteByte('\n')
		}
		bundle.WriteByte('\n')
	}
	supportText := redactor.Redact(bundle.String())

	if !opts.Yes {
		if err := confirmExport(opts, supportText); err != nil {
			return "", err
		}
	}

	outPath := opts.OutPath
	if outPath == "" {
		outPath = fmt.Sprintf("gsbwifi-alive-support-%s.zip", now().Format("20060102-150405"))
	}
	if err := writeZip(outPath, supportText, files, redactor); err != nil {
		return "", err
	}
	absolute, absErr := filepath.Abs(outPath)
	if absErr == nil {
		outPath = absolute
	}
	return outPath, nil
}

func confirmExport(opts ExportOptions, supportText string) error {
	stdout := opts.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stdin := opts.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}

	sample := supportText
	if len(sample) > 4000 {
		sample = sample[:4000] + "\n... (önizleme kısaltıldı)"
	}
	fmt.Fprintf(stdout, "=== Destek paketi önizlemesi ===\n%s\n\n", sample)
	fmt.Fprint(stdout, "Anonimleştirilmiş paket oluşturulsun mu? [y/N]: ")

	scanner := bufio.NewScanner(stdin)
	if !scanner.Scan() {
		return ErrNotConfirmed
	}
	answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
	switch answer {
	case "y", "yes", "e", "evet":
		return nil
	default:
		return ErrNotConfirmed
	}
}

func readLogFiles(dir string, maxBytes int64) ([]logFile, error) {
	if dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read log directory %s: %w", dir, err)
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasPrefix(entry.Name(), LogFileName) {
			names = append(names, entry.Name())
		}
	}
	// Oldest rotation first, active file last.
	sort.SliceStable(names, func(i, j int) bool {
		return logOrder(names[i]) < logOrder(names[j])
	})

	var files []logFile
	remaining := maxBytes
	for _, name := range names {
		if remaining <= 0 {
			break
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if int64(len(data)) > remaining {
			data = data[int64(len(data))-remaining:]
		}
		remaining -= int64(len(data))
		files = append(files, logFile{Name: name, Content: data})
	}
	return files, nil
}

func logOrder(name string) int {
	suffix := strings.TrimPrefix(name, LogFileName)
	if suffix == "" {
		return 0
	}
	number, err := strconv.Atoi(strings.TrimPrefix(suffix, "."))
	if err != nil {
		return 0
	}
	return -number
}

func writeZip(outPath, supportText string, files []logFile, redactor *Redactor) error {
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create export directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".gsbwifi-support-*.zip")
	if err != nil {
		return fmt.Errorf("create temporary export file: %w", err)
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempName)
		}
	}()

	archive := zip.NewWriter(temp)
	if err := addZipEntry(archive, "summary.txt", []byte(supportText)); err != nil {
		_ = archive.Close()
		_ = temp.Close()
		return err
	}
	for _, file := range files {
		if err := addZipEntry(archive, "logs/"+file.Name, []byte(redactor.Redact(string(file.Content)))); err != nil {
			_ = archive.Close()
			_ = temp.Close()
			return err
		}
	}
	if err := archive.Close(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("finalize export archive: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("sync export archive: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close export archive: %w", err)
	}
	if err := os.Remove(outPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("replace existing export %s: %w", outPath, err)
	}
	if err := os.Rename(tempName, outPath); err != nil {
		return fmt.Errorf("write export %s: %w", outPath, err)
	}
	cleanup = false
	return nil
}

func addZipEntry(archive *zip.Writer, name string, content []byte) error {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	header.SetMode(0o600)
	writer, err := archive.CreateHeader(header)
	if err != nil {
		return fmt.Errorf("create archive entry %s: %w", name, err)
	}
	if _, err := writer.Write(content); err != nil {
		return fmt.Errorf("write archive entry %s: %w", name, err)
	}
	return nil
}
