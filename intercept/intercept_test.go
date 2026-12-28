package intercept_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/intercept"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/testing/proxytesting"
	"github.com/empijei/web-proxy/ui"
)

func waitForPending(t *testing.T, eng *intercept.Engine, count int) []ui.InterceptPendingItem {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := eng.State()
		if len(st.Pending) >= count {
			return st.Pending
		}
		time.Sleep(15 * time.Millisecond) //nolint:forbidigo // Short polling wait in test helper.
	}
	t.Fatalf("timed out waiting for %d pending intercept items (got %d)", count, len(eng.State().Pending))
	return nil
}

func TestInterceptEditRequestAndResponse(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	db := a.Do(history.OpenDB(ctx, ":memory:"))
	t.Cleanup(func() { _ = db.Close() })
	rec := a.Do(history.NewRecorder(ctx, db))
	t.Cleanup(rec.Stop)

	eng := intercept.NewEngine(nil)
	t.Cleanup(eng.Stop)
	eng.SetConfig(ui.InterceptConfigRequest{
		Enabled:            true,
		InterceptRequests:  true,
		InterceptResponses: true,
	})

	ca, caPool := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:intercept"))
	p.Intercept(eng.MiddleWare())
	p.Intercept(rec.MiddleWare())

	var gotUpstreamBody string
	var gotUpstreamHeader string
	targetHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotUpstreamBody = string(b)
		gotUpstreamHeader = r.Header.Get("X-Edited")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"from":"upstream"}`))
	})
	remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, targetHandler)

	type respResult struct {
		status int
		body   string
		err    error
	}
	done := make(chan respResult, 1)
	go func() {
		resp, err := cl.Post(remote+"/submit", "application/json", strings.NewReader(`{"from":"client"}`))
		if err != nil {
			done <- respResult{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		done <- respResult{status: resp.StatusCode, body: string(b), err: err}
	}()

	// 1. Request is paused in queue.
	pending := waitForPending(t, eng, 1)
	a.Is(ui.InterceptPhaseRequest, pending[0].Phase)

	// Invalid HTTP edit should be rejected without removing the item from queue.
	err := eng.Resolve(ui.InterceptResolveRequest{
		ID:        pending[0].ID,
		Action:    ui.InterceptActionForward,
		EditedRaw: "NOT-VALID-HTTP",
	})
	a.Err("parse edited HTTP request", err)
	a.Is(1, len(eng.State().Pending))

	// Edit request using LF-only newlines (simulating browser textarea) and a longer body.
	editedReq := strings.ReplaceAll(pending[0].Raw, "\r\n", "\n")
	editedReq = strings.Replace(editedReq, "\n\n", "\nX-Edited: yes\n\n", 1)
	editedReq = strings.Replace(editedReq, `{"from":"client"}`, `{"from":"edited-client-longer-body"}`, 1)

	a.No(eng.Resolve(ui.InterceptResolveRequest{
		ID:        pending[0].ID,
		Action:    ui.InterceptActionForward,
		EditedRaw: editedReq,
	}))

	// 2. Response is paused in queue.
	pending = waitForPending(t, eng, 1)
	a.Is(ui.InterceptPhaseResponse, pending[0].Phase)

	editedResp := strings.ReplaceAll(pending[0].Raw, "\r\n", "\n")
	editedResp = strings.Replace(editedResp, `{"from":"upstream"}`, `{"from":"edited-response-longer"}`, 1)

	a.No(eng.Resolve(ui.InterceptResolveRequest{
		ID:        pending[0].ID,
		Action:    ui.InterceptActionForward,
		EditedRaw: editedResp,
	}))

	res := <-done
	a.No(res.err)
	a.Is(http.StatusOK, res.status)
	a.Is(`{"from":"edited-response-longer"}`, res.body)
	a.Is(`{"from":"edited-client-longer-body"}`, gotUpstreamBody)
	a.Is("yes", gotUpstreamHeader)

	// History recorded both original and edited request & response.
	entries := a.Do(rec.GetAll(ctx))
	a.Is(1, len(entries))
	e := entries[0]
	a.Is(true, e.Metadata.RequestEdited)
	a.Is(true, e.Metadata.ResponseEdited)
	a.Is(true, strings.Contains(e.OriginalRequest(), `{"from":"client"}`))
	a.Is(true, strings.Contains(e.EditedRequest(), `{"from":"edited-client-longer-body"}`))
	a.Is(true, strings.Contains(e.OriginalResponse(), `{"from":"upstream"}`))
	a.Is(true, strings.Contains(e.EditedResponse(), `{"from":"edited-response-longer"}`))
}

func TestInterceptDropAndRulesAndAPI(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	eng := intercept.NewEngine(nil)
	t.Cleanup(eng.Stop)

	mux := http.NewServeMux()
	eng.RegisterAPI(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cfgRPC := ui.InterceptConfigEP.RemoteWithOrigin(srv.URL)
	addRuleRPC := ui.InterceptRuleAddEP.RemoteWithOrigin(srv.URL)
	resolveRPC := ui.InterceptResolveEP.RemoteWithOrigin(srv.URL)

	// Enable interception with a breakpoint rule matching POST only.
	_ = a.Do(cfgRPC(ctx, ui.InterceptConfigRequest{
		Enabled:           true,
		InterceptRequests: true,
	}))
	_ = a.Do(addRuleRPC(ctx, ui.InterceptRuleAddRequest{
		Phase:  ui.InterceptPhaseRequest,
		Method: http.MethodPost,
	}))

	var upstreamHits atomic.Int32
	ca, caPool := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:drop"))
	p.Intercept(eng.MiddleWare())
	remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))

	// GET should bypass the POST-only breakpoint rule without pausing.
	getResp := a.Do(cl.Get(remote + "/bypass"))
	_ = getResp.Body.Close()
	a.Is(http.StatusOK, getResp.StatusCode)
	a.Is(int32(1), upstreamHits.Load())

	// POST should pause and then be dropped without hitting upstream.
	postDone := make(chan *http.Response, 1)
	go func() {
		resp, err := cl.Post(remote+"/blocked", "text/plain", strings.NewReader("drop me"))
		if err != nil {
			postDone <- nil
			return
		}
		postDone <- resp
	}()

	pending := waitForPending(t, eng, 1)
	_ = a.Do(resolveRPC(ctx, ui.InterceptResolveRequest{
		ID:     pending[0].ID,
		Action: ui.InterceptActionDrop,
	}))

	droppedResp := <-postDone
	a.Be(droppedResp != nil)
	defer func() { _ = droppedResp.Body.Close() }()
	a.Is(http.StatusBadGateway, droppedResp.StatusCode)
	a.Is("true", droppedResp.Header.Get("X-Wapty-Dropped"))
	a.Is(int32(1), upstreamHits.Load())
}
