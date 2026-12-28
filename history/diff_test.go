package history_test

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/ui"
)

func TestDecodeHTTPMessageGzipAndDiff(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	var gz bytes.Buffer
	gw := gzip.NewWriter(&gz)
	_, err := gw.Write([]byte(`{"role":"guest","count":1}`))
	a.No(err)
	a.No(gw.Close())

	rawGzip := "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Encoding: gzip\r\n\r\n" + gz.String()
	dec := history.DecodeHTTPMessage(rawGzip)
	a.Is("gzip", dec.ContentEncoding)
	a.Is(false, dec.IsBinary)
	a.Is(`{"role":"guest","count":1}`, string(dec.Body))
	a.Is(true, strings.Contains(dec.PrettyBodyText(), `"role": "guest"`))

	// Compare two recorded entries over HistoryDiffEP.
	db := a.Do(history.OpenDB(ctx, ":memory:"))
	t.Cleanup(func() { _ = db.Close() })
	rec := a.Do(history.NewRecorder(ctx, db))
	t.Cleanup(rec.Stop)

	a.No(rec.RecordExternal(ctx, ui.HistoryMetadataResponse{
		ID: 1, ProxyName: "test", Scheme: "https", Host: "api.test", Method: "GET",
		PathAndQuery: "/me", StatusCode: 200, ContentType: "application/json", StartedAt: time.Now().UTC(),
	}, "GET /me HTTP/1.1\r\nHost: api.test\r\nX-User: alice\r\n\r\n", rawGzip))

	a.No(rec.RecordExternal(ctx, ui.HistoryMetadataResponse{
		ID: 2, ProxyName: "test", Scheme: "https", Host: "api.test", Method: "GET",
		PathAndQuery: "/me", StatusCode: 403, ContentType: "application/json", StartedAt: time.Now().UTC(),
	}, "GET /me HTTP/1.1\r\nHost: api.test\r\nX-User: bob\r\n\r\n", "HTTP/1.1 403 Forbidden\r\nContent-Type: application/json\r\nX-Denied: true\r\n\r\n{\"role\":\"admin\",\"count\":1}"))

	mux := http.NewServeMux()
	rec.RegisterAPI(ctx, mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	diffRPC := ui.HistoryDiffEP.RemoteWithOrigin(srv.URL)
	diff := a.Do(diffRPC(ctx, ui.HistoryDiffRequest{ID1: 1, ID2: 2}))
	a.Is(200, diff.StatusA)
	a.Is(403, diff.StatusB)
	a.Is(true, len(diff.RequestHeaderDiffs) >= 1)
	a.Is(true, len(diff.ResponseHeaderDiffs) >= 1)
	a.Is(true, len(diff.ResponseBodyDiff) >= 2)
}
