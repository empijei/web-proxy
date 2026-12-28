package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/ui"
	"github.com/empijei/web-proxy/ui/api"
)

func TestWithAuthMiddleware(t *testing.T) {
	a := tst.Go(t)
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	srv := httptest.NewServer(api.WithAuth("super-secret-token", inner))
	t.Cleanup(srv.Close)

	// Unauthenticated /ca.crt and / are allowed.
	rCA := a.Do(http.Get(srv.URL + ui.CACertPath))
	_ = rCA.Body.Close()
	a.Is(http.StatusOK, rCA.StatusCode)

	rRoot := a.Do(http.Get(srv.URL + "/"))
	_ = rRoot.Body.Close()
	a.Is(http.StatusOK, rRoot.StatusCode)

	// Unauthenticated /api/* and /mcp return 401.
	rAPI := a.Do(http.Get(srv.URL + ui.SessionInfoPath))
	_ = rAPI.Body.Close()
	a.Is(http.StatusUnauthorized, rAPI.StatusCode)

	rMCP := a.Do(http.Post(srv.URL+ui.MCPPath, "application/json", nil))
	_ = rMCP.Body.Close()
	a.Is(http.StatusUnauthorized, rMCP.StatusCode)

	// Query-string ?token= must be rejected to avoid secret leakage in URLs/logs/history.
	rQuery := a.Do(http.Get(srv.URL + ui.SessionInfoPath + "?token=super-secret-token"))
	_ = rQuery.Body.Close()
	a.Is(http.StatusUnauthorized, rQuery.StatusCode)

	// Valid Bearer header succeeds.
	req := a.Do(http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+ui.SessionInfoPath, nil))
	req.Header.Set("Authorization", "Bearer super-secret-token")
	rAuth := a.Do(http.DefaultClient.Do(req))
	_ = rAuth.Body.Close()
	a.Is(http.StatusOK, rAuth.StatusCode)

	// POST /api/auth/login exchanges bearer token for an HttpOnly SameSite=Strict session cookie.
	rLogin := a.Do(http.Post(srv.URL+api.AuthLoginPath, "application/json", strings.NewReader(`{"token":"super-secret-token"}`)))
	_ = rLogin.Body.Close()
	a.Is(http.StatusOK, rLogin.StatusCode)
	cookies := rLogin.Cookies()
	a.Is(1, len(cookies))
	a.Is(true, cookies[0].HttpOnly)
	a.Is(http.SameSiteStrictMode, cookies[0].SameSite)

	// Cookie authenticates subsequent API requests without Bearer header or query token.
	reqCookie := a.Do(http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+ui.SessionInfoPath, nil))
	reqCookie.AddCookie(cookies[0])
	rCookie := a.Do(http.DefaultClient.Do(reqCookie))
	_ = rCookie.Body.Close()
	a.Is(http.StatusOK, rCookie.StatusCode)

	// POST /api/auth/logout clears the session cookie.
	rLogout := a.Do(http.Post(srv.URL+api.AuthLogoutPath, "application/json", nil))
	_ = rLogout.Body.Close()
	a.Is(http.StatusOK, rLogout.StatusCode)
	logoutCookies := rLogout.Cookies()
	a.Is(1, len(logoutCookies))
	a.Is(-1, logoutCookies[0].MaxAge)

	// Repeated failed login attempts trigger 429 rate limiting.
	for range 10 {
		rBad := a.Do(http.Post(srv.URL+api.AuthLoginPath, "application/json", strings.NewReader(`{"token":"wrong"}`)))
		_ = rBad.Body.Close()
		a.Is(http.StatusUnauthorized, rBad.StatusCode)
	}
	rThrottled := a.Do(http.Post(srv.URL+api.AuthLoginPath, "application/json", strings.NewReader(`{"token":"super-secret-token"}`)))
	_ = rThrottled.Body.Close()
	a.Is(http.StatusTooManyRequests, rThrottled.StatusCode)
	a.Is("60", rThrottled.Header.Get("Retry-After"))

	// Even with a valid Bearer header on /api/*, the same throttled IP is rate-limited,
	// whereas a headerless browser probe still gets 401 cleanly.
	reqThrottledBearer := a.Do(http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+ui.SessionInfoPath, nil))
	reqThrottledBearer.Header.Set("Authorization", "Bearer super-secret-token")
	rBearer429 := a.Do(http.DefaultClient.Do(reqThrottledBearer))
	_ = rBearer429.Body.Close()
	a.Is(http.StatusTooManyRequests, rBearer429.StatusCode)

	rNoAuth401 := a.Do(http.Get(srv.URL + ui.SessionInfoPath))
	_ = rNoAuth401.Body.Close()
	a.Is(http.StatusUnauthorized, rNoAuth401.StatusCode)

	// Fresh server: brute-forcing Authorization: Bearer directly on /api/* also triggers 429.
	srv2 := httptest.NewServer(api.WithAuth("super-secret-token", inner))
	t.Cleanup(srv2.Close)
	for range 10 {
		rBadBearer := a.Do(http.NewRequestWithContext(t.Context(), http.MethodGet, srv2.URL+ui.SessionInfoPath, nil))
		rBadBearer.Header.Set("Authorization", "Bearer guess")
		resp := a.Do(http.DefaultClient.Do(rBadBearer))
		_ = resp.Body.Close()
		a.Is(http.StatusUnauthorized, resp.StatusCode)
	}
	rBlockedBearer := a.Do(http.NewRequestWithContext(t.Context(), http.MethodGet, srv2.URL+ui.SessionInfoPath, nil))
	rBlockedBearer.Header.Set("Authorization", "Bearer super-secret-token")
	resp429 := a.Do(http.DefaultClient.Do(rBlockedBearer))
	_ = resp429.Body.Close()
	a.Is(http.StatusTooManyRequests, resp429.StatusCode)
}
