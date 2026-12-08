// Package logx provides structured logging, secret masking, log rotation and
// anonymised support-bundle export for gsbwifi-alive.
package logx

import (
	"context"
	"log/slog"
	"strings"
)

// Secret is a string that must never appear in logs. All formatting verbs
// (String, GoString, %v, %+v, slog) render it as "***".
type Secret string

// String implements fmt.Stringer.
func (s Secret) String() string { return "***" }

// GoString implements fmt.GoStringer so that %#v is also safe.
func (s Secret) GoString() string { return "***" }

// LogValue implements slog.LogValuer.
func (s Secret) LogValue() slog.Value { return slog.StringValue("***") }

// Reveal returns the underlying value. Callers must not log the result.
func (s Secret) Reveal() string { return string(s) }

// ValidTC reports whether s is a structurally valid 11-digit Turkish
// national identity number (T.C. Kimlik No), including both checksum digits.
func ValidTC(s string) bool {
	if len(s) != 11 || s[0] == '0' {
		return false
	}
	var digits [11]int
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
		digits[i] = int(s[i] - '0')
	}
	odd := digits[0] + digits[2] + digits[4] + digits[6] + digits[8]
	even := digits[1] + digits[3] + digits[5] + digits[7]
	if ((odd*7-even)%10+10)%10 != digits[9] {
		return false
	}
	sum := 0
	for i := 0; i < 10; i++ {
		sum += digits[i]
	}
	return sum%10 == digits[10]
}

// MaskTC replaces every checksum-valid 11-digit T.C. Kimlik No in s with
// "***". Eleven-digit numbers that fail the checksum (timestamps, counters)
// are left untouched, which keeps logs useful.
func MaskTC(s string) string {
	if len(s) < 11 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] < '0' || s[i] > '9' {
			b.WriteByte(s[i])
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		run := s[i:j]
		if len(run) == 11 && ValidTC(run) {
			b.WriteString("***")
		} else {
			b.WriteString(run)
		}
		i = j
	}
	return b.String()
}

// maskingHandler wraps a slog.Handler and masks T.C. Kimlik numbers in the
// message and in every string attribute.
type maskingHandler struct {
	inner slog.Handler
}

func (h maskingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h maskingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return maskingHandler{inner: h.inner.WithAttrs(maskAttrs(attrs))}
}

func (h maskingHandler) WithGroup(name string) slog.Handler {
	return maskingHandler{inner: h.inner.WithGroup(name)}
}

func (h maskingHandler) Handle(ctx context.Context, record slog.Record) error {
	masked := slog.NewRecord(record.Time, record.Level, MaskTC(record.Message), record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		masked.AddAttrs(maskAttr(attr))
		return true
	})
	return h.inner.Handle(ctx, masked)
}

func maskAttrs(attrs []slog.Attr) []slog.Attr {
	out := make([]slog.Attr, len(attrs))
	for i, attr := range attrs {
		out[i] = maskAttr(attr)
	}
	return out
}

func maskAttr(attr slog.Attr) slog.Attr {
	if isSensitiveKey(attr.Key) {
		attr.Value = slog.StringValue("***")
		return attr
	}
	attr.Value = attr.Value.Resolve()
	switch attr.Value.Kind() {
	case slog.KindString:
		attr.Value = slog.StringValue(MaskTC(attr.Value.String()))
	case slog.KindGroup:
		group := attr.Value.Group()
		attr.Value = slog.GroupValue(maskAttrs(group)...)
	}
	return attr
}

func isSensitiveKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	for _, marker := range []string{
		"password", "passwd", "sifre", "şifre", "secret", "token",
		"authorization", "auth-header", "api-key", "api_key", "apikey",
		"cookie", "jsessionid", "sessionid", "private-key", "private_key",
	} {
		if strings.Contains(k, marker) {
			return true
		}
	}
	return false
}
