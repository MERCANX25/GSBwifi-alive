package portal

import (
	"crypto/tls"
	"net"
	"net/http"
	"time"
)

const (
	defaultTimeout   = 15 * time.Second
	defaultUserAgent = "gsbwifi-alive (+https://github.com/Mefamex/GSBwifi-alive)"
)

// newHTTPClient returns the hardened client used for all portal traffic:
//   - redirects are never followed (CheckRedirect is pinned, even for
//     injected clients);
//   - TLS verification is always on (InsecureSkipVerify stays false);
//   - environment proxies are ignored so that requests cannot be rerouted;
//   - every request has a timeout.
func newHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConns:          8,
		IdleConnTimeout:       60 * time.Second,
	}
	return &http.Client{
		Timeout:       timeout,
		Transport:     transport,
		CheckRedirect: noRedirect,
	}
}

func noRedirect(*http.Request, []*http.Request) error {
	// Returning ErrUseLastResponse exposes the original 3xx response to the
	// caller instead of following the Location header.
	return http.ErrUseLastResponse
}
