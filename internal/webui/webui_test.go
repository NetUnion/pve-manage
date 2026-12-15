package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func newTestFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                {Data: []byte("<!doctype html><title>test</title>")},
		"assets/index-abcdefgh.js":  {Data: []byte("console.log('hashed')")},
		"assets/index-abcdefgh.css": {Data: []byte("body{}")},
		"assets/app.js":             {Data: []byte("console.log('unhashed')")},
		"assets/app-1234567.js":     {Data: []byte("console.log('too-short')")},
		"cloud.png":                 {Data: []byte("png")},
	}
}

func TestIndexCachingAndETag(t *testing.T) {
	handler := handlerFromFS(newTestFS())

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", first.Code)
	}
	if got := first.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := first.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache", got)
	}
	etag := first.Header().Get("ETag")
	if etag == "" || !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) {
		t.Fatalf("ETag = %q, want strong quoted ETag", etag)
	}

	second := httptest.NewRecorder()
	handler.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/index.html", nil))
	if second.Code != http.StatusOK {
		t.Fatalf("GET /index.html status = %d, want 200", second.Code)
	}
	if got := second.Header().Get("ETag"); got != etag {
		t.Fatalf("/index.html ETag = %q, want stable %q", got, etag)
	}

	for _, path := range []string{"/", "/index.html"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("If-None-Match", etag)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotModified {
			t.Fatalf("GET %s If-None-Match status = %d, want 304", path, rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("GET %s 304 body length = %d, want 0", path, rec.Body.Len())
		}
		if got := rec.Header().Get("ETag"); got != etag {
			t.Fatalf("304 ETag = %q, want %q", got, etag)
		}
	}

	// Weak validator and list handling.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("If-None-Match", `"other", W/`+etag)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("weak/list If-None-Match status = %d, want 304", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("If-None-Match", `"stale"`)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("mismatched If-None-Match status = %d body=%d, want 200 with body", rec.Code, rec.Body.Len())
	}
}

func TestAssetCachingOnlyHashed(t *testing.T) {
	handler := handlerFromFS(newTestFS())

	cases := []struct {
		path string
		want string
	}{
		{"/assets/index-abcdefgh.js", "public, max-age=31536000, immutable"},
		{"/assets/index-abcdefgh.css", "public, max-age=31536000, immutable"},
		{"/assets/app.js", "no-cache"},
		{"/assets/app-1234567.js", "no-cache"},
		{"/cloud.png", "no-cache"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tc.path, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != tc.want {
			t.Fatalf("GET %s Cache-Control = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestHandlerFromEmbeddedFS(t *testing.T) {
	handler, err := Handler()
	if err != nil {
		t.Fatalf("Handler() error: %v", err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("embedded GET / status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("ETag") == "" || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("embedded index missing cache headers: ETag=%q Cache-Control=%q",
			rec.Header().Get("ETag"), rec.Header().Get("Cache-Control"))
	}
}
