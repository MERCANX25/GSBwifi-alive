// Package portal implements captive-portal detection, login and logout.
//
// Security invariants (not overridable by configuration):
//   - Login is allowed only over HTTPS with full certificate verification.
//   - Credentials are sent only to the configured login_url host.
//   - Redirects are never followed, so cross-host redirects can neither
//     receive credentials nor be used to exfiltrate them.
//   - CAPTCHA / OTP challenges are detected and reported, never solved.
package portal

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Status is the result of a connectivity check.
type Status string

const (
	// StatusConnected means the connectivity endpoint answered 200/204.
	StatusConnected Status = "connected"
	// StatusPortalLoginNeeded means the endpoint redirected to the configured
	// portal host.
	StatusPortalLoginNeeded Status = "portal_login_needed"
	// StatusDisconnected means no usable internet and no matching portal.
	StatusDisconnected Status = "disconnected"
)

// ErrorCode is a stable, classified error identifier safe for status output.
type ErrorCode string

const (
	CodeNone               ErrorCode = ""
	CodeTLSError           ErrorCode = "tls_error"
	CodeTimeout            ErrorCode = "timeout"
	CodeCrossHostRedirect  ErrorCode = "cross_host_redirect"
	CodeInvalidCredentials ErrorCode = "invalid_credentials"
	CodeCaptchaRequired    ErrorCode = "captcha_required"
	CodeHTTPError          ErrorCode = "http_error"
	CodeNetworkError       ErrorCode = "network_error"
)

// Error is a classified portal error. It never contains a response body.
type Error struct {
	Code ErrorCode
	Err  error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return string(e.Code)
	}
	return string(e.Code) + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// CodeOf extracts the classified code from err.
func CodeOf(err error) ErrorCode {
	if err == nil {
		return CodeNone
	}
	var portalErr *Error
	if errors.As(err, &portalErr) {
		return portalErr.Code
	}
	return CodeNetworkError
}

// CheckResult describes one connectivity probe.
type CheckResult struct {
	Status   Status
	Location string
}

// Config holds portal endpoints and form details.
type Config struct {
	LoginURL      string
	LogoutURL     string
	TestURL       string
	UsernameField string
	PasswordField string
	SuccessText   string
	Timeout       time.Duration
	UserAgent     string
}

// Portal is a hardened captive-portal client.
type Portal struct {
	cfg    Config
	login  *url.URL
	logout *url.URL
	test   *url.URL
	client *http.Client
}

// New builds a portal client with the hardened HTTP transport.
func New(cfg Config) (*Portal, error) {
	return NewWithClient(cfg, nil)
}

// NewWithClient builds a portal client using the supplied HTTP client's
// transport (useful for embedding and tests). Redirect and timeout rules are
// always enforced regardless of the supplied client.
func NewWithClient(cfg Config, base *http.Client) (*Portal, error) {
	login, err := parseURL("login", cfg.LoginURL, true)
	if err != nil {
		return nil, err
	}
	logout, err := parseURL("logout", cfg.LogoutURL, false)
	if err != nil {
		return nil, err
	}
	test, err := parseURL("test", cfg.TestURL, false)
	if err != nil {
		return nil, err
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = defaultUserAgent
	}
	client := newHTTPClient(timeout)
	if base != nil {
		client.Transport = base.Transport
		client.Jar = base.Jar
		if base.Transport == nil {
			client.Transport = newHTTPClient(timeout).Transport
		}
	}

	return &Portal{cfg: cfg, login: login, logout: logout, test: test, client: client}, nil
}

func parseURL(name, raw string, required bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if required {
			return nil, fmt.Errorf("%s url must not be empty", name)
		}
		return nil, nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("parse %s url: %w", name, err)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("%s url must include a host", name)
	}
	return parsed, nil
}

// LoginHost returns the host credentials are allowed to reach.
func (p *Portal) LoginHost() string { return p.login.Host }

// clientFor returns a copy of the client with redirect following disabled.
func (p *Portal) clientFor() *http.Client {
	client := *p.client
	client.CheckRedirect = noRedirect
	if client.Timeout <= 0 {
		client.Timeout = defaultTimeout
	}
	return &client
}

// CheckInternet probes test_url without following redirects. A redirect whose
// Location host matches login_url is reported as portal_login_needed.
func (p *Portal) CheckInternet(ctx context.Context) (CheckResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.test.String(), nil)
	if err != nil {
		return CheckResult{Status: StatusDisconnected}, &Error{Code: CodeHTTPError, Err: err}
	}
	req.Header.Set("User-Agent", p.cfg.UserAgent)
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("Pragma", "no-cache")

	resp, err := p.clientFor().Do(req)
	if err != nil {
		return CheckResult{Status: StatusDisconnected}, classify(err)
	}
	defer resp.Body.Close()
	drain(resp.Body)

	switch code := resp.StatusCode; {
	case code == http.StatusOK || code == http.StatusNoContent:
		return CheckResult{Status: StatusConnected}, nil
	case code >= 300 && code < 400:
		location := strings.TrimSpace(resp.Header.Get("Location"))
		if location == "" {
			return CheckResult{Status: StatusDisconnected}, &Error{Code: CodeHTTPError, Err: errors.New("redirect without Location")}
		}
		target, parseErr := req.URL.Parse(location)
		if parseErr != nil {
			return CheckResult{Status: StatusDisconnected}, &Error{Code: CodeHTTPError, Err: errors.New("invalid redirect Location")}
		}
		if sameHost(target, p.login) {
			return CheckResult{Status: StatusPortalLoginNeeded, Location: target.String()}, nil
		}
		return CheckResult{Status: StatusDisconnected}, &Error{Code: CodeCrossHostRedirect, Err: errors.New("redirect target is not the configured portal host")}
	default:
		return CheckResult{Status: StatusDisconnected}, &Error{Code: CodeHTTPError, Err: fmt.Errorf("unexpected status %d", code)}
	}
}

// Login sends the credentials to login_url. It succeeds on a same-host
// redirect or when the 200 response contains success_text. CAPTCHA challenges
// are reported as captcha_required and never solved.
func (p *Portal) Login(ctx context.Context, tcKimlik, sifre string) error {
	if p.login.Scheme != "https" {
		return &Error{Code: CodeHTTPError, Err: errors.New("login url must use https")}
	}

	form := url.Values{}
	form.Set(p.cfg.UsernameField, tcKimlik)
	form.Set(p.cfg.PasswordField, sifre)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.login.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return &Error{Code: CodeHTTPError, Err: err}
	}
	req.Header.Set("User-Agent", p.cfg.UserAgent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	resp, err := p.clientFor().Do(req)
	if err != nil {
		return classify(err)
	}
	defer resp.Body.Close()

	switch code := resp.StatusCode; {
	case code >= 300 && code < 400:
		location := strings.TrimSpace(resp.Header.Get("Location"))
		if location == "" {
			return &Error{Code: CodeHTTPError, Err: errors.New("login redirect without Location")}
		}
		target, parseErr := req.URL.Parse(location)
		if parseErr != nil {
			return &Error{Code: CodeHTTPError, Err: errors.New("invalid login redirect Location")}
		}
		if !sameHost(target, p.login) {
			return &Error{Code: CodeCrossHostRedirect, Err: errors.New("login redirected to a different host")}
		}
		if isFailureRedirect(target, p.login) {
			return &Error{Code: CodeInvalidCredentials, Err: errors.New("portal rejected the credentials")}
		}
		return nil
	case code == http.StatusOK:
		body, readErr := readLimited(resp.Body, 256*1024)
		if readErr != nil {
			return &Error{Code: CodeNetworkError, Err: readErr}
		}
		if containsSuccess(body, p.cfg.SuccessText) {
			return nil
		}
		if containsCaptcha(body) {
			return &Error{Code: CodeCaptchaRequired, Err: errors.New("portal requires human verification")}
		}
		return &Error{Code: CodeInvalidCredentials, Err: errors.New("portal rejected the credentials")}
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		body, _ := readLimited(resp.Body, 64*1024)
		if containsCaptcha(body) {
			return &Error{Code: CodeCaptchaRequired, Err: errors.New("portal requires human verification")}
		}
		return &Error{Code: CodeInvalidCredentials, Err: fmt.Errorf("portal returned status %d", code)}
	default:
		return &Error{Code: CodeHTTPError, Err: fmt.Errorf("unexpected status %d", code)}
	}
}

// Logout requests the configured logout URL without following redirects.
func (p *Portal) Logout(ctx context.Context) error {
	if p.logout == nil {
		return &Error{Code: CodeHTTPError, Err: errors.New("logout url is not configured")}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.logout.String(), nil)
	if err != nil {
		return &Error{Code: CodeHTTPError, Err: err}
	}
	req.Header.Set("User-Agent", p.cfg.UserAgent)
	resp, err := p.clientFor().Do(req)
	if err != nil {
		return classify(err)
	}
	defer resp.Body.Close()
	drain(resp.Body)

	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent,
		http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return nil
	default:
		return &Error{Code: CodeHTTPError, Err: fmt.Errorf("unexpected status %d", resp.StatusCode)}
	}
}

func sameHost(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Hostname(), b.Hostname())
}

// failureMarkers are URL fragments that show a same-host redirect went to an
// error page instead of a success page.
var failureMarkers = []string{"error", "fail", "hata", "denied"}

// isFailureRedirect reports whether a same-host login redirect points at an
// error or login page. Spring Security portals redirect wrong passwords to
// /login?error instead of returning 401, so the redirect target must be
// inspected to classify the rejection correctly.
func isFailureRedirect(target, login *url.URL) bool {
	path := strings.ToLower(target.Path)
	probe := path + "?" + strings.ToLower(target.RawQuery)
	for _, marker := range failureMarkers {
		if strings.Contains(probe, marker) {
			return true
		}
	}
	loginPath := strings.TrimSuffix(strings.ToLower(login.Path), "/")
	if loginPath != "" && strings.TrimSuffix(path, "/") == loginPath {
		return true
	}
	base := path
	if index := strings.LastIndex(base, "/"); index >= 0 {
		base = base[index+1:]
	}
	switch base {
	case "login", "signin", "login.html", "signin.html":
		return true
	}
	return false
}

func classify(err error) *Error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Code: CodeTimeout, Err: err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &Error{Code: CodeTimeout, Err: err}
	}
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return &Error{Code: CodeTLSError, Err: err}
	}
	var unknownAuthority x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthority) {
		return &Error{Code: CodeTLSError, Err: err}
	}
	var hostnameErr x509.HostnameError
	if errors.As(err, &hostnameErr) {
		return &Error{Code: CodeTLSError, Err: err}
	}
	var invalidCert x509.CertificateInvalidError
	if errors.As(err, &invalidCert) {
		return &Error{Code: CodeTLSError, Err: err}
	}
	return &Error{Code: CodeNetworkError, Err: err}
}

func drain(body io.Reader) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 4096))
}

func readLimited(body io.Reader, limit int64) (string, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func containsSuccess(body, successText string) bool {
	successText = strings.TrimSpace(successText)
	if successText == "" {
		return false
	}
	return strings.Contains(strings.ToLower(body), strings.ToLower(successText))
}

var captchaMarkers = []string{
	"captcha",
	"doğrulama kodu",
	"dogrulama kodu",
	"güvenlik kodu",
	"guvenlik kodu",
	"tek kullanımlık şifre",
	"tek kullanimlik sifre",
}

func containsCaptcha(body string) bool {
	lower := strings.ToLower(body)
	for _, marker := range captchaMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
