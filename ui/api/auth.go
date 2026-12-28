package api

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/empijei/web-proxy/ui"
)

// WithAuth protects /api/* and /mcp routes with an optional bearer token.
// Static UI assets and /ca.crt remain accessible without authentication.
func WithAuth(token string, next http.Handler) http.Handler {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return next
	}
	want := []byte(trimmed)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		protected := strings.HasPrefix(p, ui.APIPath+"/") || p == ui.APIPath || p == ui.MCPPath
		if !protected {
			next.ServeHTTP(w, r)
			return
		}
		got := extractToken(r)
		if len(got) == 0 || subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="wapty"`)
			http.Error(w, "unauthorized: valid bearer token required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func extractToken(r *http.Request) string {
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		if tok, ok := strings.CutPrefix(auth, "Bearer "); ok {
			return strings.TrimSpace(tok)
		}
		if tok, ok := strings.CutPrefix(auth, "bearer "); ok {
			return strings.TrimSpace(tok)
		}
	}
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		return q
	}
	return ""
}
