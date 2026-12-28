package repeater_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/repeater"
	"github.com/empijei/web-proxy/testing/proxytesting"
	"github.com/empijei/web-proxy/ui"
)

func TestRepeaterCloneSendRedirectsAndPersistence(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "repeater.db")

	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/echo":
			b, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"hdr":"` + r.Header.Get("X-Test") + `","body":"` + string(b) + `"}`))
		case "/redir":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("arrived-at-final"))
		default:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}
	}))
	t.Cleanup(target.Close)

	var tabID int64

	// Session 1: capture a proxied request, clone into Repeater, edit & replay, verify history logging & redirects.
	{
		db := a.Do(history.OpenDB(ctx, dbPath))
		rec := a.Do(history.NewRecorder(ctx, db))
		ca, caPool := proxytesting.SetupCert(t)
		p := a.Do(proxy.New(ca, "test:proxy"))
		p.Intercept(rec.MiddleWare())

		rep := a.Do(repeater.NewService(ctx, db, rec, func() ui.RoundTripID {
			return p.NewRoundTrip().ID
		}))

		remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, target.Config.Handler)
		resp := a.Do(cl.Post(remote+"/echo", "text/plain", strings.NewReader("orig")))
		_ = resp.Body.Close()

		// Clone from History ID 1.
		tab := a.Do(rep.CreateTab(ctx, ui.RepeaterCreateTabRequest{SourceRoundTripID: 1}))
		tabID = tab.ID
		a.Is(ui.RoundTripID(1), tab.SourceRoundTripID)
		a.Is("https", tab.Scheme)
		a.Is(true, strings.Contains(tab.RawRequest, "orig"))

		// Edit request with LF-only newlines and longer body, send & log to History.
		edited := strings.ReplaceAll(tab.RawRequest, "\r\n", "\n")
		edited = strings.Replace(edited, "\n\n", "\nX-Test: replayed\n\n", 1)
		edited = strings.Replace(edited, "orig", "much-longer-replayed-body", 1)

		sendRes := a.Do(rep.Send(ctx, ui.RepeaterSendRequest{
			TabID:           tab.ID,
			Scheme:          tab.Scheme,
			Host:            tab.Host,
			Port:            tab.Port,
			RawRequest:      edited,
			RecordInHistory: true,
		}))
		a.Is(http.StatusCreated, sendRes.Exchange.StatusCode)
		a.Is(true, strings.Contains(sendRes.Exchange.RawResponse, `"hdr":"replayed"`))
		a.Is(true, strings.Contains(sendRes.Exchange.RawResponse, `"body":"much-longer-replayed-body"`))
		a.Is(ui.RoundTripID(2), sendRes.Exchange.HistoryRoundTripID)

		// Verify History contains both the proxied entry (#1) and replayed entry (#2).
		allHist := a.Do(rec.GetAll(ctx))
		a.Is(2, len(allHist))
		a.Is("wapty:repeater", allHist[1].Metadata.ProxyName)
		a.Is(http.StatusCreated, allHist[1].Metadata.StatusCode)

		// Test FollowRedirects=false vs FollowRedirects=true against /redir.
		redirRaw := "GET /redir HTTP/1.1\r\nHost: " + tab.Host + "\r\n\r\n"
		noFollow := a.Do(rep.Send(ctx, ui.RepeaterSendRequest{
			TabID:           tab.ID,
			Scheme:          tab.Scheme,
			Host:            tab.Host,
			Port:            tab.Port,
			RawRequest:      redirRaw,
			FollowRedirects: false,
		}))
		a.Is(http.StatusFound, noFollow.Exchange.StatusCode)

		followed := a.Do(rep.Send(ctx, ui.RepeaterSendRequest{
			TabID:           tab.ID,
			Scheme:          tab.Scheme,
			Host:            tab.Host,
			Port:            tab.Port,
			RawRequest:      redirRaw,
			FollowRedirects: true,
		}))
		a.Is(http.StatusOK, followed.Exchange.StatusCode)
		a.Is(true, strings.Contains(followed.Exchange.RawResponse, "arrived-at-final"))

		// Rename tab.
		renamed := a.Do(rep.UpdateTab(ctx, ui.RepeaterUpdateTabRequest{
			ID:   tab.ID,
			Name: "My Replay Tab",
		}))
		a.Is("My Replay Tab", renamed.Name)

		rec.Stop()
		a.No(db.Close())
	}

	// Session 2: reopen DB and verify tabs + send history persisted, and test sRPC API.
	{
		db := a.Do(history.OpenDB(ctx, dbPath))
		t.Cleanup(func() { _ = db.Close() })
		rep := a.Do(repeater.NewService(ctx, db, nil, nil))

		mux := http.NewServeMux()
		rep.RegisterAPI(mux)
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)

		listRPC := ui.RepeaterListTabsEP.RemoteWithOrigin(srv.URL)
		histRPC := ui.RepeaterHistoryEP.RemoteWithOrigin(srv.URL)
		delRPC := ui.RepeaterDeleteTabEP.RemoteWithOrigin(srv.URL)

		tabs := a.Do(listRPC(ctx, ui.RepeaterListTabsRequest{})).Tabs
		a.Is(1, len(tabs))
		a.Is("My Replay Tab", tabs[0].Name)

		exchanges := a.Do(histRPC(ctx, ui.RepeaterHistoryRequest{TabID: tabID})).Exchanges
		a.Is(3, len(exchanges))
		a.Is(http.StatusCreated, exchanges[0].StatusCode)
		a.Is(http.StatusFound, exchanges[1].StatusCode)
		a.Is(http.StatusOK, exchanges[2].StatusCode)

		// Delete tab also cleans up its history.
		_ = a.Do(delRPC(ctx, ui.RepeaterDeleteTabRequest{ID: tabID}))
		a.Is(0, len(a.Do(listRPC(ctx, ui.RepeaterListTabsRequest{})).Tabs))
		a.Is(0, len(a.Do(histRPC(ctx, ui.RepeaterHistoryRequest{TabID: tabID})).Exchanges))
	}
}
