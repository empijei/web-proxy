package collab_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/collab"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/ui"
)

func TestAnnotationsAndFindingsPersistenceAndAPI(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "collab.db")

	var findingID int64

	// Session 1: create annotations & findings via sRPC API.
	{
		db := a.Do(history.OpenDB(ctx, dbPath))
		svc := a.Do(collab.NewService(ctx, db))

		mux := http.NewServeMux()
		svc.RegisterAPI(mux)
		srv := httptest.NewServer(mux)

		upsertAnn := ui.AnnotationsUpsertEP.RemoteWithOrigin(srv.URL)
		listAnn := ui.AnnotationsListEP.RemoteWithOrigin(srv.URL)
		createFind := ui.FindingsCreateEP.RemoteWithOrigin(srv.URL)
		updateFind := ui.FindingsUpdateEP.RemoteWithOrigin(srv.URL)

		annRes := a.Do(upsertAnn(ctx, ui.AnnotationUpsertRequest{
			RoundTripID: 7,
			Tags:        []string{"auth", "idor", "auth"},
			Note:        "Check object ownership",
			Color:       "yellow",
			Author:      "agent:tester",
		}))
		a.Is([]string{"auth", "idor"}, annRes.Annotation.Tags)
		a.Is("yellow", annRes.Annotation.Color)

		listedAnn := a.Do(listAnn(ctx, ui.AnnotationsListRequest{}))
		a.Is(1, len(listedAnn.Annotations))

		// Invalid severity is rejected.
		_, err := createFind(ctx, ui.FindingCreateRequest{
			Title:    "Bad sev",
			Severity: "extreme",
		})
		a.Err("invalid severity", err)

		created := a.Do(createFind(ctx, ui.FindingCreateRequest{
			Title:       "IDOR on /api/orders",
			Severity:    "high",
			Summary:     "User A can read User B orders",
			EvidenceIDs: []ui.RoundTripID{7},
			Author:      "agent:tester",
		}))
		findingID = created.Finding.ID
		a.Is("open", created.Finding.Status)

		updated := a.Do(updateFind(ctx, ui.FindingUpdateRequest{
			ID:     findingID,
			Status: "confirmed",
		}))
		a.Is("confirmed", updated.Finding.Status)

		srv.Close()
		svc.Stop()
		a.No(db.Close())
	}

	// Session 2: reopen DB and verify persistence + deletes.
	{
		db := a.Do(history.OpenDB(ctx, dbPath))
		t.Cleanup(func() { _ = db.Close() })
		svc := a.Do(collab.NewService(ctx, db))
		t.Cleanup(svc.Stop)

		anns := a.Do(svc.ListAnnotations(ctx))
		a.Is(1, len(anns.Annotations))
		a.Is("Check object ownership", anns.Annotations[0].Note)

		finds := a.Do(svc.ListFindings(ctx))
		a.Is(1, len(finds.Findings))
		a.Is("confirmed", finds.Findings[0].Status)
		a.Is([]ui.RoundTripID{7}, finds.Findings[0].EvidenceIDs)

		a.No(svc.DeleteAnnotation(ctx, 7))
		a.No(svc.DeleteFinding(ctx, findingID))
		a.Is(0, len(a.Do(svc.ListAnnotations(ctx)).Annotations))
		a.Is(0, len(a.Do(svc.ListFindings(ctx)).Findings))
	}
}
