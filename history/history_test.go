package history_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/empijei/chans"
	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/testing/proxytesting"
	"github.com/empijei/web-proxy/ui"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func newTestRecorder(t *testing.T) *history.Recorder {
	t.Helper()
	a := tst.Sync(t)
	db := a.Do(history.OpenDB(t.Context(), ":memory:"))
	t.Cleanup(func() {
		_ = db.Close()
	})
	return a.Do(history.NewRecorder(t.Context(), db))
}

type stubInnerInterceptor struct {
	id         atomic.Uint64
	modifyReq  bool
	modifyResp bool
}

func (s *stubInnerInterceptor) mw() (proxy.RequestInterceptorMiddleWare, proxy.ResponseInterceptorMiddleWare) {
	return func(ri proxy.RequestInterceptor) proxy.RequestInterceptor {
			return func(rt *proxy.RoundTrip, req *http.Request) *http.Response {
				s.id.Store(uint64(rt.ID))
				if s.modifyReq {
					rt.RequestEdited = true
				}
				req.Header.Set("X-Request-Modified", "true")
				return ri(rt, req)
			}
		}, func(ri proxy.ResponseInterceptor) proxy.ResponseInterceptor {
			return func(rt *proxy.RoundTrip, resp *http.Response) {
				if s.modifyResp {
					rt.ResponseEdited = true
				}
				resp.Header.Set("X-Response-Modified", "true")
				ri(rt, resp)
			}
		}
}

func TestMiddleWareSingleFlight(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()
	now := time.Now()
	r := newTestRecorder(t)
	r.SetClock(func() time.Time {
		return now
	})

	evtCh := make(chan history.Entry, 1)
	{
		evts := r.Events()
		defer r.Stop()
		go func() {
			for {
				select {
				case e := <-evts:
					evtCh <- e
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	ca, caPool := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:history"))
	sii := &stubInnerInterceptor{modifyReq: true, modifyResp: true}
	p.Intercept(sii.mw())
	p.Intercept(r.MiddleWare())

	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, "bar")
	})
	remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, h)

	hresp := a.Do(cl.Post(remote+"/foo?q=42", "text/plain", strings.NewReader("foo")))
	ru := a.Do(url.Parse(remote))

	got := a.Do(r.GetAll(ctx))
	a.Be(len(got) == 1)
	e := got[0]
	t.Logf("entry:\n%s", a.Do(json.MarshalIndent(e, "", "\t")))
	a.Is(ui.HistoryMetadataResponse{
		ID:             ui.RoundTripID(sii.id.Load()),
		Scheme:         "https",
		Host:           ru.Host,
		Method:         "POST",
		PathAndQuery:   "/foo?q=42",
		StatusCode:     http.StatusTeapot,
		ContentType:    "text/plain; charset=utf-8",
		StartedAt:      now,
		ProxyName:      "test:history",
		RequestEdited:  true,
		ResponseEdited: true,
	}, e.Metadata)

	a.Is(false, strings.Contains(e.OriginalRequest(), "X-Request-Modified"))
	a.Is(true, strings.Contains(e.EditedRequest(), "X-Request-Modified"))
	a.Is(false, strings.Contains(e.OriginalResponse(), "X-Response-Modified"))
	a.Is(true, strings.Contains(e.EditedResponse(), "X-Response-Modified"))

	a.Is("true", hresp.Header.Get("X-Response-Modified"))
	evt := <-evtCh
	a.Is(evt.Metadata, e.Metadata)
	a.Is(evt.Metadata, a.Do(r.Get(ctx, evt.Metadata.ID)).Metadata)
}

func TestMiddleWare(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()
	r := newTestRecorder(t)
	{
		evts := r.Events()
		defer r.Stop()
		go func() {
			for {
				select {
				case <-evts:
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	const size = 100

	ca, caPool := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:history"))
	sii := &stubInnerInterceptor{}
	p.Intercept(sii.mw())
	p.Intercept(r.MiddleWare())
	remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, nil)

	var wg sync.WaitGroup
	for i := range size {
		wg.Go(func() {
			str := strconv.Itoa(i)
			_ = a.Do(cl.Post(remote+"/"+str, "text/plain", strings.NewReader(str)))
		})
	}
	wg.Wait()

	got := a.Do(r.GetAll(ctx))
	a.Is(size, len(got))
	prev := got[0]
	for i, e := range got[1:] {
		if e.Metadata.ID > prev.Metadata.ID {
			prev = e
			continue
		}
		t.Errorf("Detected bad ordering: index %d entry has ID %d which is less than index %d with %d", i+1, e.Metadata.ID, i, prev.Metadata.ID)
	}

	gotUntil := chans.ToSlice(ctx.Done(), r.GetUntil(ctx, size/2+1))
	a.Is(got[:size/2], gotUntil, cmpopts.IgnoreUnexported(history.Entry{}))
}

func TestPersistenceAcrossRestart(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "history.db")
	ca, caPool := proxytesting.SetupCert(t)

	// First session: record 3 requests.
	{
		db := a.Do(history.OpenDB(ctx, dbPath))
		r := a.Do(history.NewRecorder(ctx, db))
		a.Is(ui.RoundTripID(0), a.Do(r.LastID(ctx)))

		p := a.Do(proxy.New(ca, "test:session1"))
		p.Intercept(r.MiddleWare())
		remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, nil)

		for i := 1; i <= 3; i++ {
			str := strconv.Itoa(i)
			_ = a.Do(cl.Post(remote+"/s1/"+str, "text/plain", strings.NewReader("body-"+str)))
		}
		r.Stop()
		a.No(db.Close())
	}

	// Second session: reopen the same database and continue IDs monotonically.
	{
		db := a.Do(history.OpenDB(ctx, dbPath))
		t.Cleanup(func() {
			_ = db.Close()
		})
		r := a.Do(history.NewRecorder(ctx, db))
		defer r.Stop()

		lastID := a.Do(r.LastID(ctx))
		a.Is(ui.RoundTripID(3), lastID)

		p := a.Do(proxy.New(ca, "test:session2"))
		p.SetLastID(lastID)
		p.Intercept(r.MiddleWare())
		remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, nil)

		for i := 4; i <= 5; i++ {
			str := strconv.Itoa(i)
			_ = a.Do(cl.Post(remote+"/s2/"+str, "text/plain", strings.NewReader("body-"+str)))
		}

		got := a.Do(r.GetAll(ctx))
		a.Is(5, len(got))
		for idx, e := range got {
			wantID := ui.RoundTripID(idx + 1)
			a.Is(wantID, e.Metadata.ID)
			a.Is(true, strings.Contains(e.OriginalRequest(), "body-"+strconv.Itoa(idx+1)))
			a.Is(true, strings.Contains(e.OriginalResponse(), "body-"+strconv.Itoa(idx+1)))
		}
		a.Is("test:session1", got[0].Metadata.ProxyName)
		a.Is("test:session2", got[3].Metadata.ProxyName)

		_, err := r.Get(ctx, 999)
		a.Be(errors.Is(err, sql.ErrNoRows))
	}
}
