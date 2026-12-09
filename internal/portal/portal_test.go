package portal

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testConfig(loginURL, logoutURL, testURL string) Config {
	return Config{
		LoginURL:      loginURL,
		LogoutURL:     logoutURL,
		TestURL:       testURL,
		UsernameField: "j_username",
		PasswordField: "j_password",
		SuccessText:   "giriş başarılı",
		Timeout:       2 * time.Second,
	}
}

func TestCheckInternetConnected(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	p, err := New(testConfig("https://portal.example/login", "https://portal.example/logout", server.URL))
	if err != nil {
		t.Fatal(err)
	}
	result, err := p.CheckInternet(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusConnected {
		t.Fatalf("unexpected status %s", result.Status)
	}
}

func TestCheckInternetPortalRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login", http.StatusFound)
	}))
	defer server.Close()
	host := server.Listener.Addr().String()

	p, err := New(testConfig("https://"+host+"/j_spring_security_check", "https://"+host+"/logout", server.URL))
	if err != nil {
		t.Fatal(err)
	}
	result, err := p.CheckInternet(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusPortalLoginNeeded {
		t.Fatalf("unexpected status %s", result.Status)
	}
	if !strings.Contains(result.Location, "/login") {
		t.Fatalf("unexpected location %s", result.Location)
	}
}

func TestCheckInternetCrossHostRedirectRejected(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://evil.example/login")
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	p, err := New(testConfig("https://portal.example/login", "https://portal.example/logout", server.URL))
	if err != nil {
		t.Fatal(err)
	}
	result, err := p.CheckInternet(context.Background())
	if result.Status != StatusDisconnected {
		t.Fatalf("unexpected status %s", result.Status)
	}
	if CodeOf(err) != CodeCrossHostRedirect {
		t.Fatalf("unexpected error code %s", CodeOf(err))
	}
}

func TestCheckInternetTLSVerification(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	host := server.Listener.Addr().String()

	// Default transport does not trust the test certificate: TLS must fail.
	p, err := New(testConfig("https://"+host+"/login", "https://"+host+"/logout", server.URL))
	if err != nil {
		t.Fatal(err)
	}
	result, err := p.CheckInternet(context.Background())
	if result.Status != StatusDisconnected {
		t.Fatalf("unexpected status %s", result.Status)
	}
	if CodeOf(err) != CodeTLSError {
		t.Fatalf("unexpected error code %s (%v)", CodeOf(err), err)
	}
}

func newTLSPortal(t *testing.T, handler http.Handler, timeout time.Duration) (*Portal, string) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	host := server.Listener.Addr().String()
	cfg := testConfig("https://"+host+"/j_spring_security_check", "https://"+host+"/logout", "https://"+host+"/test")
	cfg.Timeout = timeout
	p, err := NewWithClient(cfg, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return p, host
}

func TestLoginRejectsPlainHTTP(t *testing.T) {
	var called atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p, err := New(testConfig(server.URL+"/login", server.URL+"/logout", server.URL+"/test"))
	if err != nil {
		t.Fatal(err)
	}
	err = p.Login(context.Background(), "test-user", "secret")
	if CodeOf(err) != CodeHTTPError {
		t.Fatalf("unexpected code %s", CodeOf(err))
	}
	if called.Load() {
		t.Fatal("credentials must not be sent over plain HTTP")
	}
}

func TestLoginSameHostRedirectSucceeds(t *testing.T) {
	p, _ := newTLSPortal(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method %s", r.Method)
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.PostForm.Get("j_username") != "test-user" || r.PostForm.Get("j_password") != "secret" {
			t.Errorf("unexpected form %v", r.PostForm)
		}
		http.Redirect(w, r, "/home", http.StatusFound)
	}), time.Second)

	if err := p.Login(context.Background(), "test-user", "secret"); err != nil {
		t.Fatalf("expected success: %v", err)
	}
}

func TestLoginSameHostErrorRedirectRejectsCredentials(t *testing.T) {
	p, _ := newTLSPortal(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login?error=1", http.StatusFound)
	}), time.Second)

	err := p.Login(context.Background(), "test-user", "wrong")
	if CodeOf(err) != CodeInvalidCredentials {
		t.Fatalf("unexpected code %s (%v)", CodeOf(err), err)
	}
}

func TestLoginSameHostIndexRedirectSucceeds(t *testing.T) {
	p, _ := newTLSPortal(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/index.html", http.StatusFound)
	}), time.Second)

	if err := p.Login(context.Background(), "test-user", "secret"); err != nil {
		t.Fatalf("expected success: %v", err)
	}
}

func TestLoginCrossHostRedirectRejected(t *testing.T) {
	p, _ := newTLSPortal(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://evil.example/home")
		w.WriteHeader(http.StatusFound)
	}), time.Second)

	err := p.Login(context.Background(), "test-user", "secret")
	if CodeOf(err) != CodeCrossHostRedirect {
		t.Fatalf("unexpected code %s", CodeOf(err))
	}
}

func TestLoginSuccessText(t *testing.T) {
	p, _ := newTLSPortal(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>Giriş Başarılı</html>"))
	}), time.Second)

	if err := p.Login(context.Background(), "test-user", "secret"); err != nil {
		t.Fatalf("expected success: %v", err)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	p, _ := newTLSPortal(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>Şifre hatalı</html>"))
	}), time.Second)

	err := p.Login(context.Background(), "test-user", "wrong")
	if CodeOf(err) != CodeInvalidCredentials {
		t.Fatalf("unexpected code %s", CodeOf(err))
	}
}

func TestLoginCaptchaDetected(t *testing.T) {
	p, _ := newTLSPortal(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<form><div class="g-recaptcha"></div></form>`))
	}), time.Second)

	err := p.Login(context.Background(), "test-user", "secret")
	if CodeOf(err) != CodeCaptchaRequired {
		t.Fatalf("unexpected code %s", CodeOf(err))
	}
}

func TestLoginTimeout(t *testing.T) {
	p, _ := newTLSPortal(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}), 100*time.Millisecond)

	err := p.Login(context.Background(), "test-user", "secret")
	if CodeOf(err) != CodeTimeout {
		t.Fatalf("unexpected code %s (%v)", CodeOf(err), err)
	}
}

func TestLogout(t *testing.T) {
	p, _ := newTLSPortal(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "/")
		w.WriteHeader(http.StatusFound)
	}), time.Second)

	if err := p.Logout(context.Background()); err != nil {
		t.Fatalf("expected logout success: %v", err)
	}
}

func TestLogoutNetworkError(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	host := server.Listener.Addr().String()
	cfg := testConfig("https://"+host+"/login", "https://"+host+"/logout", "https://"+host+"/test")
	p, err := NewWithClient(cfg, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	server.Close()

	err = p.Logout(context.Background())
	if CodeOf(err) != CodeNetworkError {
		t.Fatalf("unexpected code %s (%v)", CodeOf(err), err)
	}
}

func TestCodeOfNil(t *testing.T) {
	if CodeOf(nil) != CodeNone {
		t.Fatal("nil must map to empty code")
	}
	if CodeOf(errors.New("plain")) != CodeNetworkError {
		t.Fatal("plain error must map to network_error")
	}
}
