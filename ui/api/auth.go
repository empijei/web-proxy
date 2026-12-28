package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/empijei/web-proxy/ui"
)

const (
	// AuthLoginPath exchanges a valid bearer token for an HttpOnly SameSite=Strict session cookie.
	AuthLoginPath = ui.APIPath + "/auth/login"
	// AuthLogoutPath clears the HttpOnly browser session cookie.
	AuthLogoutPath = ui.APIPath + "/auth/logout"

	sessionCookieName = "wapty_session"
	maxLoginBodyBytes = 4096
)

func computeSessionCookie(secret []byte, token string) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte("wapty-session:"))
	_, _ = mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

// WithAuth protects /api/* and /mcp routes with an optional bearer token or HttpOnly session cookie.
// Static UI assets and /ca.crt remain accessible without authentication.
func WithAuth(token string, next http.Handler) http.Handler {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return next
	}
	wantToken := []byte(trimmed)

	secret := make([]byte, 32) //nolint:mnd // 256-bit per-process HMAC key.
	if _, err := rand.Read(secret); err != nil {
		panic("generate session HMAC secret: " + err.Error())
	}
	wantCookie := []byte(computeSessionCookie(secret, trimmed))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == AuthLoginPath {
			handleAuthLogin(w, r, wantToken, string(wantCookie))
			return
		}
		if p == AuthLogoutPath {
			handleAuthLogout(w, r)
			return
		}
		protected := strings.HasPrefix(p, ui.APIPath+"/") || p == ui.APIPath || p == ui.MCPPath
		if !protected {
			next.ServeHTTP(w, r)
			return
		}
		if hasValidBearer(r, wantToken) || hasValidSessionCookie(r, wantCookie) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="wapty"`)
		http.Error(w, "unauthorized: valid bearer token or session cookie required", http.StatusUnauthorized)
	})
}

func buildSessionCookie(value string, maxAge int, isTLS bool) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Local loopback UI runs over HTTP; HttpOnly and SameSite=Strict are always enforced.
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   isTLS,
	}
}

func handleAuthLogin(w http.ResponseWriter, r *http.Request, wantToken []byte, cookieVal string) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	got := extractBearerHeader(r)
	if got == "" {
		var body struct {
			Token string `json:"token"`
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, maxLoginBodyBytes))
		if err == nil {
			_ = json.Unmarshal(raw, &body)
			got = strings.TrimSpace(body.Token)
		}
	}
	if len(got) == 0 || subtle.ConstantTimeCompare([]byte(got), wantToken) != 1 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="wapty"`)
		http.Error(w, "unauthorized: invalid bearer token", http.StatusUnauthorized)
		return
	}
	http.SetCookie(w, buildSessionCookie(cookieVal, 0, r.TLS != nil))
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	http.SetCookie(w, buildSessionCookie("", -1, r.TLS != nil))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func extractBearerHeader(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if auth == "" {
		return ""
	}
	if tok, ok := strings.CutPrefix(auth, "Bearer "); ok {
		return strings.TrimSpace(tok)
	}
	if tok, ok := strings.CutPrefix(auth, "bearer "); ok {
		return strings.TrimSpace(tok)
	}
	return ""
}

func hasValidBearer(r *http.Request, wantToken []byte) bool {
	got := extractBearerHeader(r)
	return len(got) > 0 && subtle.ConstantTimeCompare([]byte(got), wantToken) == 1
}

func hasValidSessionCookie(r *http.Request, wantCookie []byte) bool {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), wantCookie) == 1
}
