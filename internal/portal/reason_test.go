package portal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestReasonOfReturnsSafeClassifiedReasons(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{name: "nil", err: nil, want: ""},
		{name: "invalid credentials", err: &Error{Code: CodeInvalidCredentials, Err: errors.New("portal rejected the credentials")}, want: "portal_rejected_credentials"},
		{name: "captcha", err: &Error{Code: CodeCaptchaRequired, Err: errors.New("portal requires human verification")}, want: "captcha_or_otp"},
		{name: "timeout", err: &Error{Code: CodeTimeout, Err: context.DeadlineExceeded}, want: "timeout"},
		{name: "cancelled", err: &Error{Code: CodeNetworkError, Err: context.Canceled}, want: "context_cancelled"},
		{name: "dns", err: &Error{Code: CodeNetworkError, Err: errors.New("dial tcp: lookup wifi.gsb.gov.tr: no such host")}, want: "dns"},
		{name: "refused", err: &Error{Code: CodeNetworkError, Err: errors.New("dial tcp 127.0.0.1:443: connection refused")}, want: "connection_refused"},
		{name: "reset", err: &Error{Code: CodeNetworkError, Err: errors.New("read tcp: connection reset by peer")}, want: "connection_reset"},
		{name: "unreachable", err: &Error{Code: CodeNetworkError, Err: errors.New("dial tcp: network is unreachable")}, want: "network_unreachable"},
		{name: "tls certificate", err: &Error{Code: CodeTLSError, Err: errors.New("x509: certificate signed by unknown authority")}, want: "tls_certificate"},
		{name: "tls hostname", err: &Error{Code: CodeTLSError, Err: errors.New("x509: certificate is valid for other.example")}, want: "tls_hostname"},
		{name: "http 401", err: &Error{Code: CodeInvalidCredentials, Err: fmt.Errorf("portal returned status %d", 401)}, want: "http_4xx"},
		{name: "http 503", err: &Error{Code: CodeHTTPError, Err: fmt.Errorf("unexpected status %d", 503)}, want: "http_5xx"},
		{name: "cross host", err: &Error{Code: CodeCrossHostRedirect, Err: errors.New("login redirected to a different host")}, want: "cross_host_redirect"},
		{name: "redirect without location", err: &Error{Code: CodeHTTPError, Err: errors.New("login redirect without Location")}, want: "redirect_without_location"},
		{name: "invalid redirect location", err: &Error{Code: CodeHTTPError, Err: errors.New("invalid login redirect Location")}, want: "invalid_redirect_location"},
		{name: "unknown network", err: &Error{Code: CodeNetworkError, Err: errors.New("raw secret detail should not escape")}, want: "network"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ReasonOf(tc.err); got != tc.want {
				t.Fatalf("ReasonOf() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHTTPStatusOf(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{err: nil, want: 0},
		{err: &Error{Code: CodeHTTPError, Err: errors.New("unexpected status 503")}, want: 503},
		{err: &Error{Code: CodeInvalidCredentials, Err: errors.New("portal returned status 401")}, want: 401},
		{err: &Error{Code: CodeNetworkError, Err: errors.New("no status here")}, want: 0},
	}
	for _, tc := range cases {
		if got := HTTPStatusOf(tc.err); got != tc.want {
			t.Fatalf("HTTPStatusOf(%v)=%d want %d", tc.err, got, tc.want)
		}
	}
}

func TestReasonOfDoesNotReturnRawServerText(t *testing.T) {
	secret := "synthetic-server-secret"
	err := &Error{Code: CodeHTTPError, Err: fmt.Errorf("unexpected status 500: %s", secret)}
	if got := ReasonOf(err); strings.Contains(got, secret) {
		t.Fatalf("ReasonOf leaked raw detail %q", got)
	}
}
