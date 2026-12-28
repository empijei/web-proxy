package history_test

import (
	"context"
	"iter"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/empijei/chans"
	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/testing/proxytesting"
	"github.com/empijei/web-proxy/ui"
)

func TestHistory(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()
	r := newTestRecorder(t)
	const size = 15
	var i int

	ca, caPool := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:api_history"))
	p.Intercept(r.MiddleWare())
	remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, nil)

	for range size / 3 {
		i++
		str := strconv.Itoa(i)
		_ = a.Do(cl.Post(remote+"/"+str, "text/plain", strings.NewReader(str)))
	}

	mux := http.NewServeMux()
	apiCtx, closeAPI := context.WithCancel(ctx)
	r.RegisterAPI(apiCtx, mux)
	apiSrv := httptest.NewServer(mux)

	rpc := ui.HistoryMetadataEP.RemoteWithOrigin(apiSrv.URL)
	req := ui.HistoryMetadataRequest{}

	first := a.Do(rpc(ctx, req))
	for range size / 3 {
		i++
		str := strconv.Itoa(i)
		_ = a.Do(cl.Post(remote+"/"+str, "text/plain", strings.NewReader(str)))
	}
	second := a.Do(rpc(ctx, req))
	for range size / 3 {
		i++
		str := strconv.Itoa(i)
		_ = a.Do(cl.Post(remote+"/"+str, "text/plain", strings.NewReader(str)))
	}
	third := a.Do(rpc(ctx, req))

	chans.Sleep(ctx.Done(), 50*time.Millisecond)
	closeAPI()

	consume := func(in iter.Seq2[ui.HistoryMetadataResponse, error]) []ui.HistoryMetadataResponse {
		t.Helper()
		var accum []ui.HistoryMetadataResponse
		for v, err := range in {
			a.No(err)
			accum = append(accum, v)
		}
		return accum
	}
	got1 := consume(first)
	got2 := consume(second)
	got3 := consume(third)
	a.Is(got1, got2)
	a.Is(got2, got3)
	a.Is(size, len(got1))
	// This test forces serialized data, so it should be returned in the same order.
	a.Is(true, slices.IsSortedFunc(got1, func(a, b ui.HistoryMetadataResponse) int {
		return int(a.ID) - int(b.ID)
	}))
}

func TestHistoryEntryAndSearch(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()
	r := newTestRecorder(t)

	ca, caPool := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:api_search"))
	p.Intercept(r.MiddleWare())

	h := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/ok":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"needle":"found-in-resp"}`))
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not here"))
		default:
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("created"))
		}
	})
	remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, h)

	_ = a.Do(cl.Get(remote + "/ok"))
	_ = a.Do(cl.Post(remote+"/create", "text/plain", strings.NewReader("secret-req-token")))
	_ = a.Do(cl.Get(remote + "/missing"))

	mux := http.NewServeMux()
	apiCtx, closeAPI := context.WithCancel(ctx)
	t.Cleanup(closeAPI)
	r.RegisterAPI(apiCtx, mux)
	apiSrv := httptest.NewServer(mux)
	t.Cleanup(apiSrv.Close)

	entryRPC := ui.HistoryEntryEP.RemoteWithOrigin(apiSrv.URL)
	searchRPC := ui.HistorySearchEP.RemoteWithOrigin(apiSrv.URL)

	// Fetch existing entry.
	entry := a.Do(entryRPC(ctx, ui.HistoryEntryRequest{ID: 1}))
	a.Is(ui.RoundTripID(1), entry.Metadata.ID)
	a.Is(true, strings.Contains(entry.OriginalRequest, "GET /ok HTTP/1.1"))
	a.Is(true, strings.Contains(entry.OriginalResponse, "found-in-resp"))

	// Missing entry returns 404 wire error.
	_, err := entryRPC(ctx, ui.HistoryEntryRequest{ID: 999})
	a.Err("not found", err)

	// Search by method.
	posts := a.Do(searchRPC(ctx, ui.HistorySearchRequest{Method: http.MethodPost}))
	a.Is(1, len(posts.Entries))
	a.Is(ui.RoundTripID(2), posts.Entries[0].ID)

	// Search by status code range.
	notFound := a.Do(searchRPC(ctx, ui.HistorySearchRequest{StatusMin: 400, StatusMax: 499}))
	a.Is(1, len(notFound.Entries))
	a.Is(ui.RoundTripID(3), notFound.Entries[0].ID)

	// Search by body substring (request body).
	reqMatch := a.Do(searchRPC(ctx, ui.HistorySearchRequest{Query: "secret-req-token"}))
	a.Is(1, len(reqMatch.Entries))
	a.Is(ui.RoundTripID(2), reqMatch.Entries[0].ID)

	// Search by body substring (response body).
	respMatch := a.Do(searchRPC(ctx, ui.HistorySearchRequest{Query: "found-in-resp"}))
	a.Is(1, len(respMatch.Entries))
	a.Is(ui.RoundTripID(1), respMatch.Entries[0].ID)

	// Pagination.
	page1 := a.Do(searchRPC(ctx, ui.HistorySearchRequest{Limit: 2}))
	a.Is(2, len(page1.Entries))
	a.Is(true, page1.HasMore)
	page2 := a.Do(searchRPC(ctx, ui.HistorySearchRequest{AfterID: page1.Entries[1].ID, Limit: 2}))
	a.Is(1, len(page2.Entries))
	a.Is(false, page2.HasMore)
	a.Is(ui.RoundTripID(3), page2.Entries[0].ID)
}
