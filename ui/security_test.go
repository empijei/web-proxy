package ui_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/ui"
)

var cspNonceRe = regexp.MustCompile(`script-src 'nonce-([A-Za-z0-9+/=]+)' 'strict-dynamic'`)

func TestStaticHandlerStrictCSPTrustedTypesAndSecurityHeaders(t *testing.T) {
	a := tst.Go(t)

	srv := httptest.NewServer(ui.SecurityHeaders(ui.StaticHandler("")))
	t.Cleanup(srv.Close)

	fetchIndex := func(path string) (http.Header, string, string) {
		resp := a.Do(http.Get(srv.URL + path))
		defer func() { _ = resp.Body.Close() }()
		a.Is(http.StatusOK, resp.StatusCode)
		body := string(a.Do(io.ReadAll(resp.Body)))
		csp := resp.Header.Get("Content-Security-Policy")
		m := cspNonceRe.FindStringSubmatch(csp)
		a.Is(2, len(m))
		return resp.Header, body, m[1]
	}

	h1, body1, nonce1 := fetchIndex("/")
	_, _, nonce2 := fetchIndex("/spa/fallback")

	// Per-request cryptographic nonces must never repeat.
	a.Be(nonce1 != nonce2)
	a.Is(true, len(nonce1) >= 20)

	// Strict nonce-only CSP + Trusted Types assertions.
	csp := h1.Get("Content-Security-Policy")
	a.Is(true, strings.Contains(csp, "default-src 'none'"))
	a.Is(true, strings.Contains(csp, "base-uri 'none'"))
	a.Is(true, strings.Contains(csp, "object-src 'none'"))
	a.Is(true, strings.Contains(csp, "frame-ancestors 'none'"))
	a.Is(true, strings.Contains(csp, "script-src 'nonce-"+nonce1+"' 'strict-dynamic'"))
	a.Is(true, strings.Contains(csp, "style-src 'nonce-"+nonce1+"'"))
	a.Is(true, strings.Contains(csp, "require-trusted-types-for 'script'"))
	a.Is(true, strings.Contains(csp, "trusted-types lit-html"))
	a.Is(false, strings.Contains(csp, "unsafe-inline"))
	a.Is(false, strings.Contains(csp, "unsafe-eval"))

	// Every <style> and <script> tag in the served HTML carries the exact request nonce.
	a.Is(false, strings.Contains(body1, ui.CSPNoncePlaceholder))
	a.Is(true, strings.Contains(body1, `<style nonce="`+nonce1+`"`))
	a.Is(true, strings.Contains(body1, `nonce="`+nonce1+`"></script>`))

	// COOP, COEP, CORP, and standard browser security headers.
	a.Is("same-origin", h1.Get("Cross-Origin-Opener-Policy"))
	a.Is("require-corp", h1.Get("Cross-Origin-Embedder-Policy"))
	a.Is("same-origin", h1.Get("Cross-Origin-Resource-Policy"))
	a.Is("nosniff", h1.Get("X-Content-Type-Options"))
	a.Is("DENY", h1.Get("X-Frame-Options"))
	a.Is("no-referrer", h1.Get("Referrer-Policy"))
	a.Is("none", h1.Get("X-Permitted-Cross-Domain-Policies"))
	a.Is("no-store", h1.Get("Cache-Control"))
	a.Is(true, strings.Contains(h1.Get("Permissions-Policy"), "camera=()"))
}

func TestSecurityHeadersCrossOriginProtection(t *testing.T) {
	a := tst.Go(t)

	srv := httptest.NewServer(ui.SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})))
	t.Cleanup(srv.Close)

	doPost := func(headers map[string]string) *http.Response {
		req := a.Do(http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/api/test", strings.NewReader("{}")))
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		return a.Do(http.DefaultClient.Do(req))
	}

	// Cross-site browser POST must be rejected with 403 and still carry strict security headers.
	cross := doPost(map[string]string{
		"Sec-Fetch-Site": "cross-site",
		"Origin":         "https://evil.example",
	})
	defer func() { _ = cross.Body.Close() }()
	a.Is(http.StatusForbidden, cross.StatusCode)
	a.Is("same-origin", cross.Header.Get("Cross-Origin-Opener-Policy"))
	a.Is("require-corp", cross.Header.Get("Cross-Origin-Embedder-Policy"))

	// Same-origin browser POST must succeed and carry Cache-Control: no-store on /api/*.
	same := doPost(map[string]string{
		"Sec-Fetch-Site": "same-origin",
		"Origin":         srv.URL,
	})
	defer func() { _ = same.Body.Close() }()
	a.Is(http.StatusOK, same.StatusCode)
	a.Is("no-store", same.Header.Get("Cache-Control"))

	// Non-browser CLI / MCP client POST (no Sec-Fetch-Site / Origin) must succeed.
	cli := doPost(nil)
	defer func() { _ = cli.Body.Close() }()
	a.Is(http.StatusOK, cli.StatusCode)

	// Cross-site browser GET to /api/* must also be rejected with 403.
	getReq := a.Do(http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/api/fuzzer/run", nil))
	getReq.Header.Set("Sec-Fetch-Site", "cross-site")
	crossGet := a.Do(http.DefaultClient.Do(getReq))
	defer func() { _ = crossGet.Body.Close() }()
	a.Is(http.StatusForbidden, crossGet.StatusCode)
}

func TestHostGuardBlocksDNSRebinding(t *testing.T) {
	a := tst.Go(t)

	handler := ui.HostGuard("127.0.0.1:8080", []string{"wapty.internal"}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	checkHost := func(host string) int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/session", nil)
		req.Host = host
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr.Code
	}

	a.Is(http.StatusOK, checkHost("127.0.0.1:8080"))
	a.Is(http.StatusOK, checkHost("localhost:8080"))
	a.Is(http.StatusOK, checkHost("[::1]:8080"))
	a.Is(http.StatusOK, checkHost("wapty.internal:8080"))
	a.Is(http.StatusForbidden, checkHost("evil.rebind.example:8080"))
	a.Is(http.StatusForbidden, checkHost(""))
}
