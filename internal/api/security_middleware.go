package api

import (
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// csrfProtectionMiddleware rejects browser-originated cross-site writes while
// preserving requests from non-browser clients that do not send Origin/Referer.
// redirectURL supplies the public origin when TLS is terminated by a proxy.
func csrfProtectionMiddleware(redirectURL string) func(http.Handler) http.Handler {
	publicOrigin, _ := canonicalOrigin(redirectURL, true)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if csrfProtectedRequest(r) && (r.Header.Get("Sec-Fetch-Site") == "cross-site" || r.Header.Get("Sec-Fetch-Site") == "same-site" || !sameOriginRequest(r, publicOrigin)) {
				writeJSON(w, http.StatusForbidden, apiError{Error: "cross-site request forbidden"})
				return
			}
			if csrfProtectedRequest(r) && strings.HasPrefix(r.URL.Path, "/api/") && r.ContentLength != 0 {
				typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || typ != "application/json" {
					writeJSON(w, http.StatusUnsupportedMediaType, apiError{Error: "application/json required"})
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func csrfProtectedRequest(r *http.Request) bool {
	if r.URL.Path != "/auth/logout" && !strings.HasPrefix(r.URL.Path, "/api/") {
		return false
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

func sameOriginRequest(r *http.Request, publicOrigin string) bool {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	requestOrigin, ok := canonicalOrigin((&url.URL{Scheme: scheme, Host: r.Host}).String(), true)
	if !ok {
		return false
	}

	if origins := r.Header.Values("Origin"); len(origins) > 0 {
		return len(origins) == 1 && allowedOrigin(origins[0], requestOrigin, publicOrigin, false)
	}
	if referers := r.Header.Values("Referer"); len(referers) > 0 {
		return len(referers) == 1 && allowedOrigin(referers[0], requestOrigin, publicOrigin, true)
	}
	return true
}

func allowedOrigin(rawOrigin, requestOrigin, publicOrigin string, allowPath bool) bool {
	origin, ok := canonicalOrigin(rawOrigin, allowPath)
	return ok && (origin == requestOrigin || publicOrigin != "" && origin == publicOrigin)
}

func canonicalOrigin(rawURL string, allowPath bool) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Opaque != "" || u.User != nil || u.Host == "" {
		return "", false
	}
	if !allowPath && (u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "") {
		return "", false
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	hostname := strings.ToLower(u.Hostname())
	if hostname == "" {
		return "", false
	}
	port := u.Port()
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return scheme + "://" + net.JoinHostPort(hostname, port), true
}

func (s *Server) adminAuthorizationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := s.auth.CurrentUser(r)
		if err != nil {
			s.jsonError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if !user.IsAdmin {
			s.jsonError(w, http.StatusForbidden, "admin privileges required")
			return
		}
		next.ServeHTTP(w, r)
	})
}
