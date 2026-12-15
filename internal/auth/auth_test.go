package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NetUnion/pve-manage/internal/config"
	"golang.org/x/oauth2"
)

const (
	testSessionSecret = "0123456789abcdef0123456789abcdef"
	testClientSecret  = "fedcba9876543210fedcba9876543210"
)

func TestSessionSigningSecret(t *testing.T) {
	cfg := &config.App{OIDC: config.OIDC{
		ClientSecret: testClientSecret,
		Session:      config.SessionConfig{SessionSecret: testSessionSecret},
	}}
	secret, err := sessionSigningSecret(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(secret) != testSessionSecret {
		t.Fatalf("signing secret = %q, want independent session secret", secret)
	}

	cfg.OIDC.Session.SessionSecret = ""
	if _, err = sessionSigningSecret(cfg); err == nil {
		t.Fatal("missing signing key accepted")
	}
	cfg.OIDC.Session.SessionSecret = testClientSecret
	if _, err = sessionSigningSecret(cfg); err == nil {
		t.Fatal("reused client secret accepted")
	}
	cfg.OIDC.Session.SessionSecret = ""
	cfg.OIDC.ClientSecret = ""
	if _, err := sessionSigningSecret(cfg); err == nil {
		t.Fatal("empty session and client secrets were accepted")
	}
	if _, err := NewManager(context.Background(), cfg, nil); err == nil || !strings.Contains(err.Error(), "session_secret") {
		t.Fatalf("NewManager with empty secrets error = %v, want session_secret error", err)
	}
}

func TestSignedSessionCookieSecurity(t *testing.T) {
	secret := []byte(testSessionSecret)
	rec := httptest.NewRecorder()
	before := time.Now()
	if err := setSignedCookie(rec, "pve_session", "alice", secret, time.Hour, true, http.SameSiteStrictMode); err != nil {
		t.Fatal(err)
	}
	cookie, err := http.ParseSetCookie(rec.Header().Get("Set-Cookie"))
	if err != nil {
		t.Fatal(err)
	}
	if cookie.Name != "pve_session" || cookie.Path != "/" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected cookie security attributes: %+v", cookie)
	}
	if cookie.MaxAge != 3600 {
		t.Fatalf("MaxAge = %d, want 3600", cookie.MaxAge)
	}
	if cookie.Expires.Before(before.Add(59*time.Minute)) || cookie.Expires.After(before.Add(61*time.Minute)) {
		t.Fatalf("Expires = %s, want approximately one hour", cookie.Expires)
	}
	if username, ok := verifySignedCookie(cookie.Value, secret); !ok || username != "alice" {
		t.Fatalf("verifySignedCookie = %q, %v; want alice, true", username, ok)
	}

	parts := strings.Split(cookie.Value, ".")
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	var session Session
	if err := json.Unmarshal(raw, &session); err != nil {
		t.Fatal(err)
	}
	session.Username = "attacker"
	tampered, _ := json.Marshal(session)
	tamperedValue := base64.RawURLEncoding.EncodeToString(tampered) + "." + parts[1]
	if username, ok := verifySignedCookie(tamperedValue, secret); ok || username != "" {
		t.Fatalf("tampered cookie accepted as %q", username)
	}

	wrongKeyRecorder := httptest.NewRecorder()
	if err := setSignedCookie(wrongKeyRecorder, "pve_session", "alice", []byte(testClientSecret), time.Hour, true, http.SameSiteStrictMode); err != nil {
		t.Fatal(err)
	}
	wrongKeyCookie, _ := http.ParseSetCookie(wrongKeyRecorder.Header().Get("Set-Cookie"))
	if _, ok := verifySignedCookie(wrongKeyCookie.Value, secret); ok {
		t.Fatal("cookie signed with the OIDC client secret was accepted by the independent session key")
	}
	if _, ok := verifySignedCookie(cookie.Value, []byte(testClientSecret)); ok {
		t.Fatal("valid session cookie was accepted under a different key")
	}

	expiredRecorder := httptest.NewRecorder()
	if err := setSignedCookie(expiredRecorder, "pve_session", "alice", secret, -time.Minute, true, http.SameSiteStrictMode); err != nil {
		t.Fatal(err)
	}
	expiredCookie, _ := http.ParseSetCookie(expiredRecorder.Header().Get("Set-Cookie"))
	if _, ok := verifySignedCookie(expiredCookie.Value, secret); ok {
		t.Fatal("expired session was accepted")
	}

	emptyRecorder := httptest.NewRecorder()
	if err := setSignedCookie(emptyRecorder, "pve_session", "alice", nil, time.Hour, true, http.SameSiteStrictMode); err == nil {
		t.Fatal("empty-key signing succeeded")
	}
	if got := emptyRecorder.Header().Get("Set-Cookie"); got != "" {
		t.Fatalf("empty-key signing emitted %q", got)
	}
	if _, ok := verifySignedCookie(cookie.Value, nil); ok {
		t.Fatal("empty-key verification accepted a session")
	}
}

func TestLoginStateAndLogoutCookieConfiguration(t *testing.T) {
	cfg := &config.App{OIDC: config.OIDC{Session: config.SessionConfig{
		CookieName:     "pve_session",
		CookieSecure:   false,
		CookieSameSite: "lax",
		MaxAgeSeconds:  3600,
	}}}
	manager := &Manager{
		cfg:    cfg,
		secret: []byte(testSessionSecret),
		oauth2: &oauth2.Config{ClientID: "client", Endpoint: oauth2.Endpoint{AuthURL: "https://id.example.test/authorize"}},
	}

	loginRecorder := httptest.NewRecorder()
	manager.HandleLogin(loginRecorder, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
	stateCookie, err := http.ParseSetCookie(loginRecorder.Header().Get("Set-Cookie"))
	if err != nil {
		t.Fatal(err)
	}
	if stateCookie.Secure || stateCookie.SameSite != http.SameSiteLaxMode || !stateCookie.HttpOnly || stateCookie.MaxAge != 600 {
		t.Fatalf("unexpected state cookie attributes: %+v", stateCookie)
	}
	if state, ok := verifySignedCookie(stateCookie.Value, manager.secret); !ok || state == "" {
		t.Fatal("state cookie was not signed with the session secret")
	}

	cfg.OIDC.Session.CookieSecure = true
	cfg.OIDC.Session.CookieSameSite = "strict"
	logoutRecorder := httptest.NewRecorder()
	manager.HandleLogout(logoutRecorder, httptest.NewRequest(http.MethodPost, "/auth/logout", nil))
	logoutCookie, err := http.ParseSetCookie(logoutRecorder.Header().Get("Set-Cookie"))
	if err != nil {
		t.Fatal(err)
	}
	if !logoutCookie.Secure || logoutCookie.SameSite != http.SameSiteStrictMode || !logoutCookie.HttpOnly || logoutCookie.Path != "/" || logoutCookie.MaxAge != -1 {
		t.Fatalf("unexpected logout cookie attributes: %+v", logoutCookie)
	}
}
