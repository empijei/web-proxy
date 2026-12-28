package rewrite_test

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
	"github.com/empijei/web-proxy/rewrite"
	"github.com/empijei/web-proxy/testing/proxytesting"
	"github.com/empijei/web-proxy/ui"
)

func TestRewriteEngineMiddlewareAndPersistence(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	dbPath := filepath.Join(t.TempDir(), "rewrite.db")
	db := a.Do(history.OpenDB(ctx, dbPath))
	t.Cleanup(func() { _ = db.Close() })

	rec := a.Do(history.NewRecorder(ctx, db))
	t.Cleanup(rec.Stop)

	eng := a.Do(rewrite.NewEngine(ctx, db))

	// Add rules:
	// 1. Inject custom request header.
	rAdd := a.Do(eng.Add(ctx, ui.RewriteAddRequest{
		Phase:       ui.InterceptPhaseRequest,
		Target:      ui.RewriteTargetHeader,
		Replacement: "X-Injected: wapty-ok",
		Comment:     "add header",
	}))
	a.Is(true, rAdd.Enabled)

	// 2. Rewrite request body with regex.
	_ = a.Do(eng.Add(ctx, ui.RewriteAddRequest{
		Phase:        ui.InterceptPhaseRequest,
		Target:       ui.RewriteTargetBody,
		IsRegex:      true,
		MatchPattern: `role=guest`,
		Replacement:  "role=operator-extended",
	}))

	// 3. Strip CSP response header.
	_ = a.Do(eng.Add(ctx, ui.RewriteAddRequest{
		Phase:        ui.InterceptPhaseResponse,
		Target:       ui.RewriteTargetHeader,
		MatchPattern: "Content-Security-Policy:",
	}))

	// 4. Rewrite response header via regex.
	_ = a.Do(eng.Add(ctx, ui.RewriteAddRequest{
		Phase:        ui.InterceptPhaseResponse,
		Target:       ui.RewriteTargetHeader,
		IsRegex:      true,
		MatchPattern: `^X-Banner: old-(.+)$`,
		Replacement:  "X-Banner: new-$1",
	}))

	// 5. Rewrite response body literally (length changes -> Content-Length updated).
	_ = a.Do(eng.Add(ctx, ui.RewriteAddRequest{
		Phase:        ui.InterceptPhaseResponse,
		Target:       ui.RewriteTargetBody,
		MatchPattern: "HELLO",
		Replacement:  "REWRITTEN-LONGER-HELLO",
	}))

	var seenHeader, seenBody string
	target := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenHeader = r.Header.Get("X-Injected")
		b, _ := io.ReadAll(r.Body)
		seenBody = string(b)
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.Header().Set("X-Banner", "old-v1")
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("prefix HELLO suffix"))
	})

	ca, caPool := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:rewrite"))
	p.Intercept(eng.MiddleWare())
	p.Intercept(rec.MiddleWare())

	remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, target)

	resp := a.Do(cl.Post(remote+"/check", "text/plain", strings.NewReader("role=guest")))
	defer func() { _ = resp.Body.Close() }()
	respBody := string(a.Do(io.ReadAll(resp.Body)))

	a.Is("wapty-ok", seenHeader)
	a.Is("role=operator-extended", seenBody)
	a.Is("", resp.Header.Get("Content-Security-Policy"))
	a.Is("new-v1", resp.Header.Get("X-Banner"))
	a.Is("prefix REWRITTEN-LONGER-HELLO suffix", respBody)

	// History should record both original and edited payloads.
	entry := a.Do(rec.Get(ctx, 1))
	a.Is(true, entry.Metadata.RequestEdited)
	a.Is(true, entry.Metadata.ResponseEdited)
	a.Is(true, strings.Contains(entry.OriginalRequest(), "role=guest"))
	a.Is(true, strings.Contains(entry.EditedRequest(), "role=operator-extended"))
	a.Is(true, strings.Contains(entry.OriginalResponse(), "prefix HELLO suffix"))
	a.Is(true, strings.Contains(entry.EditedResponse(), "REWRITTEN-LONGER-HELLO"))

	// Toggle off injected header rule & verify reload persistence on a fresh Engine.
	a.No(eng.Toggle(ctx, rAdd.ID, false))
	eng2 := a.Do(rewrite.NewEngine(ctx, db))
	rules := eng2.List()
	a.Is(5, len(rules))
	a.Is(false, rules[0].Enabled)
}

func TestRewriteSRPCAPI(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	db := a.Do(history.OpenDB(ctx, ":memory:"))
	t.Cleanup(func() { _ = db.Close() })

	eng := a.Do(rewrite.NewEngine(ctx, db))
	mux := http.NewServeMux()
	eng.RegisterAPI(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	addRPC := ui.RewriteAddEP.RemoteWithOrigin(srv.URL)
	listRPC := ui.RewriteListEP.RemoteWithOrigin(srv.URL)
	toggleRPC := ui.RewriteToggleEP.RemoteWithOrigin(srv.URL)
	deleteRPC := ui.RewriteDeleteEP.RemoteWithOrigin(srv.URL)

	added := a.Do(addRPC(ctx, ui.RewriteAddRequest{
		Phase:       ui.InterceptPhaseRequest,
		Target:      ui.RewriteTargetHeader,
		Replacement: "X-From-API: 1",
		Comment:     "api rule",
	}))
	a.Is(true, added.Rule.ID > 0)

	listed := a.Do(listRPC(ctx, ui.RewriteListRequest{}))
	a.Is(1, len(listed.Rules))

	_ = a.Do(toggleRPC(ctx, ui.RewriteToggleRequest{
		ID:      added.Rule.ID,
		Enabled: false,
	}))
	listed = a.Do(listRPC(ctx, ui.RewriteListRequest{}))
	a.Is(false, listed.Rules[0].Enabled)

	_ = a.Do(deleteRPC(ctx, ui.RewriteDeleteRequest{ID: added.Rule.ID}))
	listed = a.Do(listRPC(ctx, ui.RewriteListRequest{}))
	a.Is(0, len(listed.Rules))
}
