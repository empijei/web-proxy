package api_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/ui"
	"github.com/empijei/web-proxy/ui/api"
)

func TestCACertDownload(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	db := a.Do(history.OpenDB(ctx, ":memory:"))
	t.Cleanup(func() {
		_ = db.Close()
	})
	r := a.Do(history.NewRecorder(ctx, db))
	t.Cleanup(r.Stop)

	wantPEM := []byte("-----BEGIN CERTIFICATE-----\nFAKE\n-----END CERTIFICATE-----\n")
	mux := http.NewServeMux()
	api.Setup(ctx, mux, api.Services{
		History:   r,
		CACertPEM: wantPEM,
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	resp := a.Do(http.Get(srv.URL + ui.CACertPath))
	defer func() { _ = resp.Body.Close() }()

	a.Is(http.StatusOK, resp.StatusCode)
	a.Is("application/x-x509-ca-cert", resp.Header.Get("Content-Type"))
	got := a.Do(io.ReadAll(resp.Body))
	a.Is(string(wantPEM), string(got))
}
