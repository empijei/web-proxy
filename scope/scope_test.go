package scope_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/scope"
	"github.com/empijei/web-proxy/ui"
)

func TestScopeMatchingAndPersistence(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "scope.db")

	// Session 1: create rules and test matching.
	{
		db := a.Do(history.OpenDB(ctx, dbPath))
		m := a.Do(scope.NewManager(ctx, db))

		// Default (no rules): everything is in scope.
		a.Is(true, m.InScope("https", "example.com", "/anything"))

		// Add include rule for *.example.com/api (with port stripping).
		inc := a.Do(m.Add(ctx, ui.ScopeAddRequest{
			Scheme:      "https",
			HostPattern: "*.example.com",
			PathPrefix:  "/api",
		}))
		a.Is(true, inc.Enabled)

		a.Is(true, m.InScope("https", "app.example.com:443", "/api/users"))
		a.Is(false, m.InScope("http", "app.example.com", "/api/users"))
		a.Is(false, m.InScope("https", "other.org", "/api/users"))
		a.Is(false, m.InScope("https", "app.example.com", "/static/logo.png"))

		// Add exclude rule via regex.
		exc := a.Do(m.Add(ctx, ui.ScopeAddRequest{
			Exclude:     true,
			HostPattern: `re:^admin\.example\.com`,
		}))
		a.Is(false, m.InScope("https", "admin.example.com", "/api/secret"))
		a.Is(true, m.InScope("https", "app.example.com", "/api/public"))

		// Disabling exclude rule allows admin again.
		a.No(m.Toggle(ctx, exc.ID, false))
		a.Is(true, m.InScope("https", "admin.example.com", "/api/secret"))

		// Re-enable exclude and verify invalid regex returns an error.
		a.No(m.Toggle(ctx, exc.ID, true))
		_, err := m.Add(ctx, ui.ScopeAddRequest{HostPattern: "re:[invalid"})
		a.Err("invalid host regex", err)

		a.No(db.Close())
	}

	// Session 2: reopen DB and verify rules persisted.
	{
		db := a.Do(history.OpenDB(ctx, dbPath))
		t.Cleanup(func() { _ = db.Close() })
		m := a.Do(scope.NewManager(ctx, db))

		rules := m.List()
		a.Is(2, len(rules))
		a.Is(true, m.InScope("https", "app.example.com", "/api/v1"))
		a.Is(false, m.InScope("https", "admin.example.com", "/api/v1"))
	}
}

func TestScopeAPI(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	db := a.Do(history.OpenDB(ctx, ":memory:"))
	t.Cleanup(func() { _ = db.Close() })
	m := a.Do(scope.NewManager(ctx, db))

	mux := http.NewServeMux()
	m.RegisterAPI(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	listRPC := ui.ScopeListEP.RemoteWithOrigin(srv.URL)
	addRPC := ui.ScopeAddEP.RemoteWithOrigin(srv.URL)
	toggleRPC := ui.ScopeToggleEP.RemoteWithOrigin(srv.URL)
	deleteRPC := ui.ScopeDeleteEP.RemoteWithOrigin(srv.URL)
	settingsRPC := ui.ScopeSettingsEP.RemoteWithOrigin(srv.URL)

	added := a.Do(addRPC(ctx, ui.ScopeAddRequest{HostPattern: "example.com"}))
	a.Is("example.com", added.Rule.HostPattern)

	// SkipStaticAssets defaults to true.
	initial := a.Do(listRPC(ctx, ui.ScopeListRequest{}))
	a.Is(false, initial.RecordInScopeOnly)
	a.Is(true, initial.SkipStaticAssets)

	// Updating RecordInScopeOnly leaves SkipStaticAssets untouched.
	recOnly := true
	_ = a.Do(settingsRPC(ctx, ui.ScopeSettingsRequest{RecordInScopeOnly: &recOnly}))
	listed := a.Do(listRPC(ctx, ui.ScopeListRequest{}))
	a.Is(1, len(listed.Rules))
	a.Is(true, listed.RecordInScopeOnly)
	a.Is(true, listed.SkipStaticAssets)

	// Updating SkipStaticAssets leaves RecordInScopeOnly untouched.
	skipStatic := false
	updated := a.Do(settingsRPC(ctx, ui.ScopeSettingsRequest{SkipStaticAssets: &skipStatic}))
	a.Is(true, updated.RecordInScopeOnly)
	a.Is(false, updated.SkipStaticAssets)

	_ = a.Do(toggleRPC(ctx, ui.ScopeToggleRequest{ID: added.Rule.ID, Enabled: false}))
	a.Is(false, a.Do(listRPC(ctx, ui.ScopeListRequest{})).Rules[0].Enabled)

	_ = a.Do(deleteRPC(ctx, ui.ScopeDeleteRequest{ID: added.Rule.ID}))
	a.Is(0, len(a.Do(listRPC(ctx, ui.ScopeListRequest{})).Rules))
}
