package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCSRFProtectionMiddleware(t *testing.T) {
	for _, tc := range []struct {
		name       string
		method     string
		path       string
		origin     string
		referer    string
		wantStatus int
		wantNext   bool
	}{
		{name: "cross-site API write", method: http.MethodPost, path: "/api/vms", origin: "https://attacker.example", wantStatus: http.StatusForbidden},
		{name: "cross-site logout", method: http.MethodPost, path: "/auth/logout", origin: "https://attacker.example", wantStatus: http.StatusForbidden},
		{name: "cross-site referer", method: http.MethodDelete, path: "/api/vms/1", referer: "https://attacker.example/form", wantStatus: http.StatusForbidden},
		{name: "null origin", method: http.MethodPatch, path: "/api/vms/1", origin: "null", wantStatus: http.StatusForbidden},
		{name: "malformed origin", method: http.MethodPost, path: "/api/vms", origin: "https://service.example.test https://attacker.example", wantStatus: http.StatusForbidden},
		{name: "scheme downgrade", method: http.MethodPost, path: "/api/vms", origin: "https://service.example.test", wantStatus: http.StatusForbidden},
		{name: "same-origin origin", method: http.MethodPost, path: "/api/vms", origin: "http://service.example.test", wantStatus: http.StatusNoContent, wantNext: true},
		{name: "same-origin default port", method: http.MethodPost, path: "/api/vms", origin: "http://service.example.test:80", wantStatus: http.StatusNoContent, wantNext: true},
		{name: "same-origin referer", method: http.MethodDelete, path: "/api/vms/1", referer: "http://service.example.test/vms/1?edit=true", wantStatus: http.StatusNoContent, wantNext: true},
		{name: "non-browser without source headers", method: http.MethodPatch, path: "/api/vms/1", wantStatus: http.StatusNoContent, wantNext: true},
		{name: "safe read", method: http.MethodGet, path: "/api/vms", origin: "https://attacker.example", wantStatus: http.StatusNoContent, wantNext: true},
		{name: "unprotected path", method: http.MethodPost, path: "/auth/login", origin: "https://attacker.example", wantStatus: http.StatusNoContent, wantNext: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			handler := csrfProtectionMiddleware("")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequest(tc.method, "http://service.example.test"+tc.path, nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.referer != "" {
				req.Header.Set("Referer", tc.referer)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if called != tc.wantNext {
				t.Fatalf("next called = %v, want %v", called, tc.wantNext)
			}
		})
	}
}

func TestCSRFProtectionAcceptsConfiguredPublicOrigin(t *testing.T) {
	handler := csrfProtectionMiddleware("https://service.example.test/auth/callback")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodPost, "http://service.example.test/api/vms", nil)
	req.Header.Set("Origin", "https://service.example.test")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("proxied same-site request status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
}

func TestServerAuthenticationBoundaries(t *testing.T) {
	f := newContractFixture(t)

	for _, path := range []string{"/api/admin/vm-tasks", "/api/admin/users"} {
		t.Run(path, func(t *testing.T) {
			unauthenticated := f.request(http.MethodGet, path, "")
			contractRequireStatus(t, unauthenticated, http.StatusUnauthorized)
			forbidden := f.request(http.MethodGet, path, "alice")
			contractRequireStatus(t, forbidden, http.StatusForbidden)
		})
	}
	admin := f.request(http.MethodGet, "/api/admin/vm-tasks", "admin")
	contractRequireStatus(t, admin, http.StatusOK)

	writeRequest := func(source string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, fmt.Sprintf("/api/vms/%d", f.ids[contractAliceAlpha]), nil)
		req.AddCookie(f.cookie("alice"))
		if source != "" {
			req.Header.Set("Origin", source)
		}
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		return rec
	}
	contractRequireStatus(t, writeRequest("https://attacker.example"), http.StatusForbidden)
	// The empty JSON body reaches the handler and fails decoding, proving that
	// same-origin and non-browser writes are not rejected by CSRF protection.
	contractRequireStatus(t, writeRequest("http://example.com"), http.StatusBadRequest)
	contractRequireStatus(t, writeRequest(""), http.StatusBadRequest)

	logoutRequest := func(origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		return rec
	}
	crossSiteLogout := logoutRequest("https://attacker.example")
	contractRequireStatus(t, crossSiteLogout, http.StatusForbidden)
	if got := crossSiteLogout.Header().Get("Set-Cookie"); got != "" {
		t.Fatalf("cross-site logout cleared a cookie: %q", got)
	}
	contractRequireStatus(t, logoutRequest("http://example.com"), http.StatusFound)
	contractRequireStatus(t, logoutRequest(""), http.StatusFound)
}
