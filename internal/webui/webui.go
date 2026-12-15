package webui

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

//go:embed static/*
var staticFS embed.FS

// hashedAsset matches Vite's content-hashed asset filenames, e.g.
// "index-BkAH_yS7.js". Only files matching this pattern get immutable caching.
var hashedAsset = regexp.MustCompile(`-[A-Za-z0-9_-]{8,32}\.[A-Za-z0-9]+$`)

func Handler() (http.Handler, error) {
	root, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, err
	}
	return handlerFromFS(root), nil
}

func handlerFromFS(root fs.FS) http.Handler {
	indexData, indexErr := fs.ReadFile(root, "index.html")
	indexETag := ""
	if indexErr == nil {
		sum := sha256.Sum256(indexData)
		indexETag = `"` + hex.EncodeToString(sum[:]) + `"`
	}
	fileServer := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/index.html":
			if indexErr != nil {
				http.Error(w, "index not found", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("ETag", indexETag)
			if etagMatches(r.Header.Get("If-None-Match"), indexETag) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(indexData)
			return
		default:
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				if name := path.Clean(r.URL.Path); strings.HasPrefix(name, "/assets/") {
					if hashedAsset.MatchString(path.Base(name)) && fileExists(root, name) {
						w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					} else {
						w.Header().Set("Cache-Control", "no-cache")
					}
				} else if fileExists(root, name) {
					w.Header().Set("Cache-Control", "no-cache")
				}
			}
			fileServer.ServeHTTP(w, r)
		}
	})
}

func fileExists(root fs.FS, name string) bool {
	info, err := fs.Stat(root, strings.TrimPrefix(path.Clean(name), "/"))
	return err == nil && !info.IsDir()
}

func etagMatches(header, etag string) bool {
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" {
			return true
		}
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == etag {
			return true
		}
	}
	return false
}
