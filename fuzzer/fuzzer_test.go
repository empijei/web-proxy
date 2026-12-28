package fuzzer_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/fuzzer"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/scope"
	"github.com/empijei/web-proxy/ui"
)

func hostPort(t *testing.T, rawURL string) (host string, port int) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	return u.Hostname(), p
}

func TestFuzzerPayloadsScopeBaselineAndSSE(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/admin", "/item/2":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("FOUND-SECRET-PAYLOAD"))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("nope"))
		}
	}))
	t.Cleanup(target.Close)
	host, port := hostPort(t, target.URL)

	db := a.Do(history.OpenDB(ctx, ":memory:"))
	t.Cleanup(func() { _ = db.Close() })
	sm := a.Do(scope.NewManager(ctx, db))
	svc := fuzzer.NewService(sm)

	// Built-in wordlists are exposed.
	wls := svc.Wordlists()
	a.Is(true, len(wls) >= 4)

	// 1. Scope lock rejects out-of-scope host.
	_ = a.Do(sm.Add(ctx, ui.ScopeAddRequest{HostPattern: "allowed.invalid"}))
	_, err := svc.RunSync(ctx, ui.FuzzerRunRequest{
		Scheme:       "http",
		Host:         host,
		Port:         port,
		RawRequest:   "GET /§p§ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
		Payloads:     []string{"miss"},
		EnforceScope: true,
	})
	a.Is(true, err != nil && strings.Contains(err.Error(), "out of scope"))

	// Allow 127.0.0.1 in scope.
	_ = a.Do(sm.Add(ctx, ui.ScopeAddRequest{HostPattern: host}))

	// 2. Custom payloads detect status/length diff as Interesting.
	res := a.Do(svc.RunSync(ctx, ui.FuzzerRunRequest{
		Scheme:            "http",
		Host:              host,
		Port:              port,
		RawRequest:        "GET /§path§ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
		Payloads:          []string{"miss1", "admin", "miss2"},
		Concurrency:       1,
		MaxRequestsPerSec: 100,
		EnforceScope:      true,
	}))
	a.Is(3, len(res))
	a.Is(http.StatusNotFound, res[0].StatusCode)
	a.Is(http.StatusOK, res[1].StatusCode)
	a.Is(true, res[1].Interesting)
	a.Is(true, strings.Contains(res[1].RawResponse, "FOUND-SECRET-PAYLOAD"))

	// 3. Number range wordlist.
	numRes := a.Do(svc.RunSync(ctx, ui.FuzzerRunRequest{
		Scheme:            "http",
		Host:              host,
		Port:              port,
		RawRequest:        "GET /item/§id§ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
		Wordlist:          "numbers",
		RangeStart:        1,
		RangeEnd:          3,
		Concurrency:       1,
		MaxRequestsPerSec: 100,
	}))
	a.Is(3, len(numRes))
	a.Is(http.StatusOK, numRes[1].StatusCode)
	a.Is(true, numRes[1].Interesting)

	// 4. Built-in common-paths wordlist via POST-start + SSE stream API.
	mux := http.NewServeMux()
	svc.RegisterAPI(mux)
	apiSrv := httptest.NewServer(mux)
	t.Cleanup(apiSrv.Close)

	wlRPC := ui.FuzzerWordlistsEP.RemoteWithOrigin(apiSrv.URL)
	startRPC := ui.FuzzerStartEP.RemoteWithOrigin(apiSrv.URL)
	runRPC := ui.FuzzerRunEP.RemoteWithOrigin(apiSrv.URL)

	wlResp := a.Do(wlRPC(ctx, ui.FuzzerWordlistsRequest{}))
	a.Is(len(wls), len(wlResp.Wordlists))

	started := a.Do(startRPC(ctx, ui.FuzzerRunRequest{
		Scheme:            "http",
		Host:              host,
		Port:              port,
		RawRequest:        "GET /§p§ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
		Wordlist:          "common-paths",
		Concurrency:       4,
		MaxRequestsPerSec: 2_000_000_000, // Huge RPS must clamp cleanly without ticker panic.
	}))
	a.Be(started.RunID != "")

	stream := a.Do(runRPC(ctx, ui.FuzzerStreamRequest(started)))
	var streamed []ui.FuzzerResult
	for item, streamErr := range stream {
		a.No(streamErr)
		streamed = append(streamed, item)
	}
	a.Is(true, len(streamed) >= 10)
	foundAdmin := false
	for _, r := range streamed {
		if r.Payload == "admin" && r.StatusCode == http.StatusOK {
			foundAdmin = true
		}
	}
	a.Is(true, foundAdmin)

	// 5. Blocked control-plane authority is rejected unconditionally.
	svc.SetBlockedAuthorities(host + ":" + strconv.Itoa(port))
	_, blockedErr := svc.RunSync(ctx, ui.FuzzerRunRequest{
		Scheme:     "http",
		Host:       host,
		Port:       port,
		RawRequest: "GET /§p§ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
		Payloads:   []string{"admin"},
	})
	a.Is(true, blockedErr != nil && strings.Contains(blockedErr.Error(), "control plane"))
	svc.SetBlockedAuthorities()

	// 6. Path-based exclude scope rule blocks rendered payload hitting /admin.
	_ = a.Do(sm.Add(ctx, ui.ScopeAddRequest{Exclude: true, HostPattern: host, PathPrefix: "/admin"}))
	pathScoped := a.Do(svc.RunSync(ctx, ui.FuzzerRunRequest{
		Scheme:       "http",
		Host:         host,
		Port:         port,
		RawRequest:   "GET /§p§ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
		Payloads:     []string{"miss", "admin"},
		Concurrency:  1,
		EnforceScope: true,
	}))
	a.Is(2, len(pathScoped))
	a.Is(http.StatusNotFound, pathScoped[0].StatusCode)
	a.Is(true, strings.Contains(pathScoped[1].Error, "out of scope"))
}
