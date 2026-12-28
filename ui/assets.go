package ui

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"
)

//go:generate npm --prefix web-client run build

//go:embed all:web-client/dist
var distFS embed.FS

// StaticHandler returns an http.Handler serving the built web-client assets.
// If devDir is non-empty, assets are served directly from disk instead of the
// embedded bundle. Unknown non-API paths fall back to index.html for SPA routing.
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

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleanPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}
		if _, err := fs.Stat(root, cleanPath); err != nil {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
}
