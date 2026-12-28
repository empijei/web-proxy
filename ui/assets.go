package ui

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
)

//go:generate npm --prefix web-client run build

//go:embed all:web-client/dist
var distFS embed.FS

// StaticHandler returns an http.Handler serving the built web-client assets.
// If devDir is non-empty, assets are served directly from disk instead of the
// embedded bundle. HTML responses receive a fresh per-request cryptographic CSP
// nonce, Trusted Types enforcement, COOP/COEP, and Cache-Control: no-store.
func StaticHandler(devDir string) http.Handler {
	var root fs.FS
	if devDir != "" {
		root = os.DirFS(devDir)
	} else {
		sub, err := fs.Sub(distFS, "web-client/dist")
		if err != nil {
			panic(err)
		}
		root = sub
	}
	fileServer := http.FileServerFS(root)

	serveIndex := func(w http.ResponseWriter, r *http.Request) {
		rawHTML, err := fs.ReadFile(root, "index.html")
		if err != nil {
			http.Error(w, "UI index.html not found", http.StatusNotFound)
			return
		}
		nonce, err := generateCSPNonce()
		if err != nil {
			http.Error(w, "failed to generate CSP nonce", http.StatusInternalServerError)
			return
		}
		body := injectNonceIntoHTML(rawHTML, nonce)

		SetBaseSecurityHeaders(w.Header())
		w.Header().Set("Content-Security-Policy", DocumentCSP(nonce))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(body)
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetBaseSecurityHeaders(w.Header())
		cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if cleanPath == "" || cleanPath == "index.html" {
			serveIndex(w, r)
			return
		}
		info, err := fs.Stat(root, cleanPath)
		if err != nil || info.IsDir() {
			serveIndex(w, r)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
