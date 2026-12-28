package api_test

import (
	"net/http"
	"net/http/httptest"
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

	// Valid Bearer header succeeds.
	req := a.Do(http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+ui.SessionInfoPath, nil))
	req.Header.Set("Authorization", "Bearer super-secret-token")
	rAuth := a.Do(http.DefaultClient.Do(req))
	_ = rAuth.Body.Close()
	a.Is(http.StatusOK, rAuth.StatusCode)

	// Valid query ?token= succeeds (for EventSource SSE / download links).
	rQuery := a.Do(http.Get(srv.URL + ui.SessionInfoPath + "?token=super-secret-token"))
	_ = rQuery.Body.Close()
	a.Is(http.StatusOK, rQuery.StatusCode)
}
