package ui

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

const (
	// CSPNoncePlaceholder is replaced with a fresh per-request cryptographic nonce when serving index.html.
	CSPNoncePlaceholder = "__WAPTY_CSP_NONCE__"

	nonceByteLen = 16

	defaultNonHTMLCSP = "default-src 'none'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'none'"
	permissionsPolicy = "accelerometer=(), autoplay=(), camera=(), display-capture=(), geolocation=(), gyroscope=(), magnetometer=(), microphone=(), midi=(), payment=(), usb=()"
)

var (
	scriptOpenTagRe = regexp.MustCompile(`(?i)<script\b([^>]*)>`)
	styleOpenTagRe  = regexp.MustCompile(`(?i)<style\b([^>]*)>`)
	nonceAttrRe     = regexp.MustCompile(`(?i)\bnonce\s*=`)
)

func generateCSPNonce() (string, error) {
	b := make([]byte, nonceByteLen)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate CSP nonce: %w", err)
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

// DocumentCSP builds the strict, nonce-only Content-Security-Policy with Trusted Types
// enforced for HTML documents served by the Wapty Web UI.
func DocumentCSP(nonce string) string {
	return fmt.Sprintf(
		"default-src 'none'; "+
			"base-uri 'none'; "+
			"object-src 'none'; "+
			"frame-ancestors 'none'; "+
			"form-action 'self'; "+
			"script-src 'nonce-%s' 'strict-dynamic'; "+
			"style-src 'nonce-%s'; "+
			"img-src 'self' data:; "+
			"font-src 'self'; "+
			"connect-src 'self'; "+
			"manifest-src 'self'; "+
			"worker-src 'none'; "+
			"require-trusted-types-for 'script'; "+
			"trusted-types lit-html",
		nonce,
		nonce,
	)
}

func injectNonceIntoHTML(raw []byte, nonce string) []byte {
	s := strings.ReplaceAll(string(raw), CSPNoncePlaceholder, nonce)
	addNonce := func(re *regexp.Regexp, tag string, input string) string {
		return re.ReplaceAllStringFunc(input, func(match string) string {
			if nonceAttrRe.MatchString(match) {
				return match
			}
			return "<" + tag + ` nonce="` + nonce + `"` + match[len("<"+tag):]
		})
	}
	s = addNonce(scriptOpenTagRe, "script", s)
	s = addNonce(styleOpenTagRe, "style", s)
	return []byte(s)
}

// SetBaseSecurityHeaders applies COOP, COEP, CORP, and standard browser hardening headers to w.
func SetBaseSecurityHeaders(h http.Header) {
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Embedder-Policy", "require-corp")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", permissionsPolicy)
	h.Set("X-Permitted-Cross-Domain-Policies", "none")
	if h.Get("Content-Security-Policy") == "" {
		h.Set("Content-Security-Policy", defaultNonHTMLCSP)
	}
}

// SecurityHeaders wraps next with strict COOP, COEP, CORP, CSP, browser hardening headers,
// and Go stdlib Cross-Origin Request Protection (Fetch metadata / Origin CSRF defense).
// HTML document responses from StaticHandler override Content-Security-Policy with a per-request
// strict nonce-only + Trusted Types policy.
func SecurityHeaders(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	protected := cop.Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetBaseSecurityHeaders(w.Header())
		protected.ServeHTTP(w, r)
	})
}
