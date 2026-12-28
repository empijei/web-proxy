package export_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/collab"
	"github.com/empijei/web-proxy/export"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/ui"
)

func TestBuildHARAndMarkdownReport(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	db := a.Do(history.OpenDB(ctx, ":memory:"))
	t.Cleanup(func() { _ = db.Close() })

	rec := a.Do(history.NewRecorder(ctx, db))
	t.Cleanup(rec.Stop)
	col := a.Do(collab.NewService(ctx, db))
	t.Cleanup(col.Stop)

	a.No(rec.RecordExternal(
		ctx,
		ui.HistoryMetadataResponse{
			ID:           1,
			ProxyName:    "test:proxy",
			Scheme:       "https",
			Host:         "app.example.test",
			Method:       "POST",
			PathAndQuery: "/api/profile",
			StatusCode:   200,
			ContentType:  "application/json",
			StartedAt:    time.Now().UTC(),
		},
		"POST /api/profile HTTP/1.1\r\nHost: app.example.test\r\nX-Test: 1\r\n\r\n{\"name\":\"alice\"}",
		"HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"ok\":true}",
	))

	harBytes := a.Do(export.BuildHAR(ctx, rec))
	var parsed struct {
		Log struct {
			Version string `json:"version"`
			Creator struct {
				Name string `json:"name"`
			} `json:"creator"`
			Entries []struct {
				Request struct {
					Method   string `json:"method"`
					URL      string `json:"url"`
					PostData *struct {
						Text string `json:"text"`
					} `json:"postData"`
				} `json:"request"`
				Response struct {
					Status  int `json:"status"`
					Content struct {
						Text string `json:"text"`
					} `json:"content"`
				} `json:"response"`
			} `json:"entries"`
		} `json:"log"`
	}
	a.No(json.Unmarshal(harBytes, &parsed))
	a.Is("1.2", parsed.Log.Version)
	a.Is("Wapty", parsed.Log.Creator.Name)
	a.Is(1, len(parsed.Log.Entries))
	a.Is("POST", parsed.Log.Entries[0].Request.Method)
	a.Is("https://app.example.test/api/profile", parsed.Log.Entries[0].Request.URL)
	a.Be(parsed.Log.Entries[0].Request.PostData != nil)
	a.Is(`{"name":"alice"}`, parsed.Log.Entries[0].Request.PostData.Text)
	a.Is(200, parsed.Log.Entries[0].Response.Status)
	a.Is(`{"ok":true}`, parsed.Log.Entries[0].Response.Content.Text)

	_ = a.Do(col.CreateFinding(ctx, ui.FindingCreateRequest{
		Title:        "Unauthenticated Profile Update",
		Severity:     "high",
		Summary:      "Endpoint accepts profile updates without session cookie.",
		EvidenceIDs:  []ui.RoundTripID{1},
		ReproRequest: "POST /api/profile HTTP/1.1\r\nHost: app.example.test\r\n\r\n{}",
		Author:       "agent:claude",
	}))

	md := a.Do(export.BuildMarkdownReport(ctx, rec, col))
	a.Is(true, strings.Contains(md, "# Wapty Security Assessment Report"))
	a.Is(true, strings.Contains(md, "HIGH: **1**"))
	a.Is(true, strings.Contains(md, "Unauthenticated Profile Update"))
	a.Is(true, strings.Contains(md, "RoundTrip #1"))
	a.Is(true, strings.Contains(md, `{"name":"alice"}`))
	a.Is(true, strings.Contains(md, `{"ok":true}`))

	// Code-fence breakout & heading newline injection protection.
	a.No(rec.RecordExternal(
		ctx,
		ui.HistoryMetadataResponse{
			ID:           2,
			ProxyName:    "test:proxy",
			Scheme:       "https",
			Host:         "app.example.test",
			Method:       "GET",
			PathAndQuery: "/fence",
			StatusCode:   200,
			StartedAt:    time.Now().UTC(),
		},
		"GET /fence HTTP/1.1\r\nHost: app.example.test\r\n\r\n",
		"HTTP/1.1 200 OK\r\n\r\n```\n![](https://evil.example/pixel)\n```",
	))
	_ = a.Do(col.CreateFinding(ctx, ui.FindingCreateRequest{
		Title:       "Title Line 1\n## Injected Heading",
		Severity:    "info",
		Summary:     "Raw <script>alert(1)</script> and [click](javascript:alert(1))",
		EvidenceIDs: []ui.RoundTripID{2},
		Author:      "agent:test",
	}))
	md2 := a.Do(export.BuildMarkdownReport(ctx, rec, col))
	a.Is(true, strings.Contains(md2, "````http\n"))
	a.Is(false, strings.Contains(md2, "Title Line 1\n## Injected Heading"))
	a.Is(true, strings.Contains(md2, "Title Line 1 ## Injected Heading"))
	a.Is(false, strings.Contains(md2, "<script>"))
	a.Is(true, strings.Contains(md2, "&lt;script&gt;"))
	a.Is(false, strings.Contains(md2, "](javascript:"))
	a.Is(true, strings.Contains(md2, "](blocked:"))
}
