package wapty_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/ui"
	"github.com/empijei/web-proxy/wapty"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	a := tst.Sync(t)
	ln := a.Do(net.Listen("tcp", "127.0.0.1:0"))
	addr := ln.Addr().String()
	a.No(ln.Close())
	return addr
}

func waitForUI(t *testing.T, ctx context.Context, uiURL string) []byte {
	t.Helper()
	a := tst.Sync(t)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(uiURL + ui.CACertPath)
		if err == nil {
			caPEM := a.Do(io.ReadAll(resp.Body))
			_ = resp.Body.Close()
			a.Is(http.StatusOK, resp.StatusCode)
			return caPEM
		}
		select {
		case <-ctx.Done():
			t.Fatal("context canceled while waiting for UI server")
		case <-time.After(25 * time.Millisecond):
		}
	}
	t.Fatalf("UI server at %s did not become ready in time", uiURL)
	return nil
}

func proxyClientForCA(t *testing.T, proxyAddr string, caPEM []byte) *http.Client {
	t.Helper()
	a := tst.Sync(t)
	pool := x509.NewCertPool()
	a.Be(pool.AppendCertsFromPEM(caPEM))
	proxyURL := a.Do(url.Parse("http://" + proxyAddr))
	return &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
			TLSClientConfig: &tls.Config{
				RootCAs: pool,
			},
		},
	}
}

func TestWaptyRun(t *testing.T) {
	t.Skip("This is to run, not to test.")
	a := tst.Sync(t)
	home := a.Do(os.UserHomeDir())
	dir := filepath.Join(home, ".wapty")
	a.No(os.MkdirAll(dir, 0o700))
	a.No(wapty.Run(t.Context(), wapty.Config{DataDir: dir}))
}

func TestRunEndToEnd(t *testing.T) {
	a := tst.Go(t)
	dataDir := t.TempDir()

	// Target HTTPS server behind the MITM proxy.
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/items":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"status":"created","needle":"fullstack-body-hit"}`))
		case "/after-restart":
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("session-2-ok"))
		default:
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("hello-wapty"))
		}
	}))
	t.Cleanup(target.Close)

	// --- Session 1 ---
	{
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		proxyAddr := freeAddr(t)
		uiAddr := freeAddr(t)
		done := make(chan error, 1)
		go func() {
			done <- wapty.Run(ctx, wapty.Config{
				DataDir:   dataDir,
				ProxyAddr: proxyAddr,
				UIAddr:    uiAddr,
			})
		}()

		uiURL := "http://" + uiAddr
		caPEM := waitForUI(t, ctx, uiURL)
		a.Be(strings.Contains(string(caPEM), "BEGIN CERTIFICATE"))

		// Embedded Web UI is served at /.
		uiResp := a.Do(http.Get(uiURL + "/"))
		uiBody := a.Do(io.ReadAll(uiResp.Body))
		_ = uiResp.Body.Close()
		a.Is(http.StatusOK, uiResp.StatusCode)
		a.Is(true, strings.Contains(string(uiBody), "<wapty-app>"))

		cl := proxyClientForCA(t, proxyAddr, caPEM)

		// CA download via magic proxy host http://wapty/ca.crt.
		magicResp := a.Do(cl.Get("http://wapty" + ui.CACertPath))
		magicBody := a.Do(io.ReadAll(magicResp.Body))
		_ = magicResp.Body.Close()
		a.Is(http.StatusOK, magicResp.StatusCode)
		a.Is(string(caPEM), string(magicBody))

		// Subscribe to live SSE traffic stream before sending HTTPS requests.
		streamCtx, cancelStream := context.WithCancel(ctx)
		defer cancelStream()
		trafficRPC := ui.HistoryMetadataEP.RemoteWithOrigin(uiURL)
		stream := a.Do(trafficRPC(streamCtx, ui.HistoryMetadataRequest{}))

		gotEvents := make(chan ui.HistoryMetadataResponse, 8)
		go func() {
			for ev, err := range stream {
				if err != nil {
					return
				}
				gotEvents <- ev
			}
		}()

		// Send two HTTPS requests through the MITM proxy.
		resp1 := a.Do(cl.Get(target.URL + "/hello?x=1"))
		_ = resp1.Body.Close()
		a.Is(http.StatusOK, resp1.StatusCode)

		resp2 := a.Do(cl.Post(target.URL+"/items", "application/json", strings.NewReader(`{"name":"demo"}`)))
		_ = resp2.Body.Close()
		a.Is(http.StatusCreated, resp2.StatusCode)

		// Verify live SSE stream received the proxied requests (magic CA + 2 HTTPS requests).
		var seen []ui.HistoryMetadataResponse
		timeout := time.After(5 * time.Second)
		for len(seen) < 3 {
			select {
			case ev := <-gotEvents:
				seen = append(seen, ev)
			case <-timeout:
				t.Fatalf("timed out waiting for SSE events; got %d", len(seen))
			}
		}
		cancelStream()

		a.Is(ui.RoundTripID(2), seen[1].ID)
		a.Is("https", seen[1].Scheme)
		a.Is(http.MethodGet, seen[1].Method)
		a.Is("/hello?x=1", seen[1].PathAndQuery)

		a.Is(ui.RoundTripID(3), seen[2].ID)
		a.Is(http.MethodPost, seen[2].Method)
		a.Is(http.StatusCreated, seen[2].StatusCode)

		// Verify full entry retrieval via sRPC.
		entryRPC := ui.HistoryEntryEP.RemoteWithOrigin(uiURL)
		entry := a.Do(entryRPC(ctx, ui.HistoryEntryRequest{ID: 3}))
		a.Is(true, strings.Contains(entry.OriginalRequest, `{"name":"demo"}`))
		a.Is(true, strings.Contains(entry.OriginalResponse, "fullstack-body-hit"))

		// Verify SQLite search via sRPC.
		searchRPC := ui.HistorySearchEP.RemoteWithOrigin(uiURL)
		found := a.Do(searchRPC(ctx, ui.HistorySearchRequest{Query: "fullstack-body-hit"}))
		a.Is(1, len(found.Entries))
		a.Is(ui.RoundTripID(3), found.Entries[0].ID)

		cancel()
		a.No(<-done)
	}

	// --- Session 2 (restart on same DataDir) ---
	{
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		proxyAddr := freeAddr(t)
		uiAddr := freeAddr(t)
		done := make(chan error, 1)
		go func() {
			done <- wapty.Run(ctx, wapty.Config{
				DataDir:   dataDir,
				ProxyAddr: proxyAddr,
				UIAddr:    uiAddr,
			})
		}()

		uiURL := "http://" + uiAddr
		caPEM := waitForUI(t, ctx, uiURL)
		cl := proxyClientForCA(t, proxyAddr, caPEM)

		resp3 := a.Do(cl.Get(target.URL + "/after-restart"))
		_ = resp3.Body.Close()
		a.Is(http.StatusOK, resp3.StatusCode)

		// Verify all 4 entries exist with monotonic IDs 1..4 across the restart.
		searchRPC := ui.HistorySearchEP.RemoteWithOrigin(uiURL)
		all := a.Do(searchRPC(ctx, ui.HistorySearchRequest{Limit: 10}))
		a.Is(4, len(all.Entries))
		a.Is(ui.RoundTripID(1), all.Entries[0].ID)
		a.Is(ui.RoundTripID(4), all.Entries[3].ID)
		a.Is("/after-restart", all.Entries[3].PathAndQuery)

		// Verify persisted entry from session 1 is still readable after restart.
		entryRPC := ui.HistoryEntryEP.RemoteWithOrigin(uiURL)
		persisted := a.Do(entryRPC(ctx, ui.HistoryEntryRequest{ID: 3}))
		a.Is(true, strings.Contains(persisted.OriginalResponse, "fullstack-body-hit"))

		cancel()
		a.No(<-done)
	}
}
