package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestLoadValidatesSessionSecurity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		mutate    func(*SessionConfig)
		wantError string
	}{
		{name: "valid independent secret"},
		{name: "missing secret cannot fall back to client secret", mutate: func(s *SessionConfig) { s.SessionSecret = "" }, wantError: "at least 32 bytes"},
		{name: "31 byte secret", mutate: func(s *SessionConfig) { s.SessionSecret = strings.Repeat("s", 31) }, wantError: "at least 32 bytes"},
		{name: "invalid cookie name", mutate: func(s *SessionConfig) { s.CookieName = "bad cookie" }, wantError: "cookie_name is invalid"},
		{name: "insecure same-site none", mutate: func(s *SessionConfig) {
			s.CookieSameSite = "none"
			s.CookieSecure = false
		}, wantError: "cookie_secure must be true"},
		{name: "secure same-site none", mutate: func(s *SessionConfig) { s.CookieSameSite = "none" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := SessionConfig{
				SessionSecret:  strings.Repeat("session-key-", 4),
				CookieName:     "pve_session",
				CookieSecure:   true,
				CookieSameSite: "lax",
				MaxAgeSeconds:  3600,
			}
			if tc.mutate != nil {
				tc.mutate(&session)
			}
			app, err := loadAppWithSession(t, session)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("Load error = %v, want error containing %q", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load failed: %v", err)
			}
			if app.OIDC.Session.SessionSecret != session.SessionSecret {
				t.Fatalf("loaded session secret = %q, want %q", app.OIDC.Session.SessionSecret, session.SessionSecret)
			}
			if app.OIDC.Session.SessionSecret == app.OIDC.ClientSecret {
				t.Fatal("session and OIDC client secrets unexpectedly match")
			}
		})
	}
}

func loadAppWithSession(t *testing.T, session SessionConfig) (*App, error) {
	t.Helper()
	root := Root{
		Cluster: map[string]Cluster{
			"main": {
				Name:      "Main",
				Limit:     10,
				StartVMID: 100,
				CPU:       map[string]CPUClass{"small": {Name: "Small", Limit: 1, MemoryLimit: 1}},
				Storage:   map[string]StorageClass{"local": {Name: "Local", Limit: 10}},
				Network: NetworkConfig{Bridge: map[string]BridgeConfig{
					"vmbr0": {
						IPv4: IPv4Config{Type: "static", StartIP: "10.0.0.1", CIDR: 24, Gateway: "10.0.0.1"},
						IPv6: IPv6Config{Type: "slaac"},
					},
				}},
			},
		},
		User: UserConfig{Limit: map[string]UserLimit{
			"default": {Number: 1, CPU: 1, Memory: 1, Storage: 1, SecurityGroup: 1, UESTC: "choose"},
		}},
	}
	oidc := OIDC{
		Issuer:       "https://id.example.test",
		ClientID:     "cloud-manage",
		ClientSecret: "a-different-oidc-client-secret",
		RedirectURL:  "https://console.example.test/auth/callback",
		Claims:       OIDCClaims{Username: "preferred_username", Groups: "groups"},
		Session:      session,
	}
	tokens := TokenFile{Cluster: map[string]ClusterToken{
		"main": {Site: "https://pve.example.test", Token: "pve-token"},
	}}

	directory := t.TempDir()
	runtime := Runtime{
		ConfigPath: filepath.Join(directory, "config.yaml"),
		OIDCPath:   filepath.Join(directory, "oidc.yaml"),
		TokenPath:  filepath.Join(directory, "token.yaml"),
	}
	for path, value := range map[string]any{
		runtime.ConfigPath: root,
		runtime.OIDCPath:   oidc,
		runtime.TokenPath:  tokens,
	} {
		data, err := yaml.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Load(runtime)
}
