package portal

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var httpStatusRe = regexp.MustCompile(`(?i)(?:unexpected status|portal returned status|status)\s+(\d{3})`)

// ReasonOf returns a stable, safe, finer-grained reason for err. It never
// returns raw server/portal/transport text. Unknown details collapse to the
// classified ErrorCode or network.
func ReasonOf(err error) string {
	if err == nil {
		return ""
	}

	var portalErr *Error
	if !errors.As(err, &portalErr) {
		return string(CodeNetworkError)
	}
	if portalErr.Err == nil {
		if portalErr.Code == CodeNone {
			return ""
		}
		return string(portalErr.Code)
	}

	msg := portalErr.Err.Error()
	lower := strings.ToLower(msg)
	code := portalErr.Code

	if errors.Is(portalErr.Err, context.Canceled) || lower == "context canceled" || strings.Contains(lower, "context canceled") {
		return "context_cancelled"
	}
	if code == CodeTimeout || errors.Is(portalErr.Err, context.DeadlineExceeded) || strings.Contains(lower, "deadline exceeded") || strings.Contains(lower, "timeout") || strings.Contains(lower, "timed out") {
		return "timeout"
	}
	if strings.Contains(lower, "portal rejected the credentials") {
		return "portal_rejected_credentials"
	}
	if code == CodeCaptchaRequired {
		return "captcha_or_otp"
	}
	if code == CodeCrossHostRedirect {
		return "cross_host_redirect"
	}
	if code == CodeTLSError || strings.Contains(lower, "x509") || strings.Contains(lower, "certificate") || strings.Contains(lower, "tls") {
		switch {
		case strings.Contains(lower, "valid for") || strings.Contains(lower, "hostname") || strings.Contains(lower, "not valid for"):
			return "tls_hostname"
		case strings.Contains(lower, "unknown authority") || strings.Contains(lower, "signed by") || strings.Contains(lower, "certificate invalid") || strings.Contains(lower, "certificate expired") || strings.Contains(lower, "not yet valid") || strings.Contains(lower, "expired"):
			return "tls_certificate"
		default:
			return "tls_certificate"
		}
	}
	if code == CodeNetworkError {
		switch {
		case strings.Contains(lower, "no such host") || strings.Contains(lower, "name resolution") || strings.Contains(lower, "dns") || strings.Contains(lower, "server misbehaving"):
			return "dns"
		case strings.Contains(lower, "connection refused"):
			return "connection_refused"
		case strings.Contains(lower, "connection reset"):
			return "connection_reset"
		case strings.Contains(lower, "broken pipe"):
			return "connection_reset"
		case strings.Contains(lower, "network is unreachable") || strings.Contains(lower, "no route to host") || strings.Contains(lower, "host is unreachable"):
			return "network_unreachable"
		case strings.Contains(lower, "connection closed") || strings.Contains(lower, "eof"):
			return "connection_closed"
		case strings.Contains(lower, "no buffer space") || strings.Contains(lower, "temporary failure"):
			return "network_temporary"
		}
	}
	if status := HTTPStatusOf(err); status != 0 {
		switch {
		case status >= 500:
			return "http_5xx"
		case status >= 400:
			return "http_4xx"
		case status >= 300:
			return "http_3xx"
		case status >= 200:
			return "http_2xx"
		default:
			return "http_status"
		}
	}
	if strings.Contains(lower, "redirect without location") {
		return "redirect_without_location"
	}
	if strings.Contains(lower, "invalid redirect location") || strings.Contains(lower, "invalid login redirect location") {
		return "invalid_redirect_location"
	}
	if strings.Contains(lower, "must use https") {
		return "login_url_not_https"
	}
	if strings.Contains(lower, "captcha") || strings.Contains(lower, "human verification") {
		return "captcha_or_otp"
	}
	if strings.Contains(lower, "portal rejected") {
		return "portal_rejected_credentials"
	}
	if code == CodeNetworkError {
		return "network"
	}
	if code == CodeNone {
		return ""
	}
	if string(code) != "" {
		return string(code)
	}
	return string(CodeNetworkError)
}

// HTTPStatusOf returns an HTTP status number embedded in a classified portal
// error. Raw server bodies are not inspected or returned.
func HTTPStatusOf(err error) int {
	if err == nil {
		return 0
	}
	var portalErr *Error
	if errors.As(err, &portalErr) && portalErr.Err != nil {
		err = portalErr.Err
	}
	match := httpStatusRe.FindStringSubmatch(err.Error())
	if len(match) < 2 {
		return 0
	}
	status, _ := strconv.Atoi(match[1])
	return status
}
