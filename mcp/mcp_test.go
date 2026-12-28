package mcp_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/agent"
	"github.com/empijei/web-proxy/collab"
	"github.com/empijei/web-proxy/fuzzer"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/intercept"
	"github.com/empijei/web-proxy/mcp"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/repeater"
	"github.com/empijei/web-proxy/rewrite"
	"github.com/empijei/web-proxy/scope"
	"github.com/empijei/web-proxy/testing/proxytesting"
	"github.com/empijei/web-proxy/ui"
)

type rpcResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type callRes struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

func postMCP(t *testing.T, url string, payload any) rpcResp {
	t.Helper()
	a := tst.Sync(t)
	body := a.Do(json.Marshal(payload))
	resp := a.Do(http.Post(url, "application/json", bytes.NewReader(body)))
	defer func() { _ = resp.Body.Close() }()
	a.Is(http.StatusOK, resp.StatusCode)
	var out rpcResp
	a.No(json.NewDecoder(resp.Body).Decode(&out))
	return out
}

func callTool(t *testing.T, url, name string, args map[string]any) callRes {
	t.Helper()
	a := tst.Sync(t)
	r := postMCP(t, url, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      name,
			"arguments": args,
		},
	})
	a.Be(r.Error == nil)
	var res callRes
	a.No(json.Unmarshal(r.Result, &res))
	return res
}

func TestMCPToolsGuardrailsAndStdioBridge(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	db := a.Do(history.OpenDB(ctx, ":memory:"))
	t.Cleanup(func() { _ = db.Close() })

	rec := a.Do(history.NewRecorder(ctx, db))
	t.Cleanup(rec.Stop)
	sm := a.Do(scope.NewManager(ctx, db))
	ie := intercept.NewEngine(sm.InScope)
	t.Cleanup(ie.Stop)
	col := a.Do(collab.NewService(ctx, db))
	t.Cleanup(col.Stop)

	ca, caPool := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:proxy"))
	p.Intercept(rec.MiddleWare())
	allocID := func() ui.RoundTripID { return p.NewRoundTrip().ID }

	rep := a.Do(repeater.NewService(ctx, db, rec, allocID))
	rw := a.Do(rewrite.NewEngine(ctx, db))
	ag := agent.NewService(rec, sm, ie, allocID)
	fz := fuzzer.NewService(sm)
	mcpSrv := mcp.NewServer(rec, sm, rep, col, ag)
	mcpSrv.SetFuzzer(fz)
	mcpSrv.SetRewrite(rw)

	target := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"path":"` + r.URL.Path + `","body":"` + string(b) + `","pad":"` + strings.Repeat("A", 100) + `"}`))
	})
	remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, target)

	// Record one initial request via proxy (ID=1).
	r1 := a.Do(cl.Post(remote+"/api/orders?user=42", "application/json", strings.NewReader(`{"item":"book"}`)))
	_ = r1.Body.Close()

	mux := http.NewServeMux()
	mux.Handle(ui.MCPPath, mcpSrv.Handler())
	apiSrv := httptest.NewServer(mux)
	t.Cleanup(apiSrv.Close)
	mcpURL := apiSrv.URL + ui.MCPPath

	// 1. initialize & tools/list.
	initResp := postMCP(t, mcpURL, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"})
	a.Be(initResp.Error == nil)
	a.Is(true, strings.Contains(string(initResp.Result), `"wapty"`))

	listResp := postMCP(t, mcpURL, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	a.Is(true, strings.Contains(string(listResp.Result), `"get_sitemap"`))
	a.Is(true, strings.Contains(string(listResp.Result), `"replay_request"`))
	a.Is(true, strings.Contains(string(listResp.Result), `"report_finding"`))

	// 2. get_sitemap and bounded get_entry.
	smRes := callTool(t, mcpURL, "get_sitemap", map[string]any{})
	a.Is(false, smRes.IsError)
	a.Is(true, strings.Contains(smRes.Content[0].Text, "/api/orders"))
	a.Is(true, strings.Contains(smRes.Content[0].Text, `"user"`))

	entryRes := callTool(t, mcpURL, "get_entry", map[string]any{
		"round_trip_id":  1,
		"max_body_bytes": 32,
	})
	a.Is(false, entryRes.IsError)
	a.Is(true, strings.Contains(entryRes.Content[0].Text, `"response_truncated": true`))

	// 3. annotate_entry + search_history filtered by tag.
	annRes := callTool(t, mcpURL, "annotate_entry", map[string]any{
		"round_trip_id": 1,
		"tags":          []string{"idor-candidate"},
		"note":          "Needs check",
		"color":         "yellow",
		"agent_name":    "claude",
	})
	a.Is(false, annRes.IsError)

	searchRes := callTool(t, mcpURL, "search_history", map[string]any{"tag": "idor-candidate"})
	a.Is(false, searchRes.IsError)
	a.Is(true, strings.Contains(searchRes.Content[0].Text, "/api/orders?user=42"))

	// 4. Scope guardrail blocks out-of-scope replay.
	_ = a.Do(sm.Add(ctx, ui.ScopeAddRequest{HostPattern: "only-this-host.invalid"}))
	blocked := callTool(t, mcpURL, "replay_request", map[string]any{
		"source_round_trip_id": 1,
		"agent_name":           "claude",
	})
	a.Is(true, blocked.IsError)
	a.Is(true, strings.Contains(blocked.Content[0].Text, "out of scope"))

	// Allow localhost in scope and replay with body override -> recorded as ID=2 under agent:claude.
	_ = a.Do(sm.Add(ctx, ui.ScopeAddRequest{HostPattern: "127.0.0.1"}))
	replayed := callTool(t, mcpURL, "replay_request", map[string]any{
		"source_round_trip_id": 1,
		"body":                 `{"item":"replayed"}`,
		"agent_name":           "claude",
	})
	a.Is(false, replayed.IsError)
	a.Is(true, strings.Contains(replayed.Content[0].Text, `"RoundTripID": 2`))
	e2 := a.Do(rec.Get(ctx, 2))
	a.Is("agent:claude", e2.Metadata.ProxyName)

	// 5. Rate-limit guardrail blocks when MaxRequestsPerMin=1 is already reached.
	ag.SetGuardrails(ui.AgentGuardrails{
		ActiveRequestsEnabled: true,
		EnforceScope:          true,
		MaxRequestsPerMin:     1,
	})
	limited := callTool(t, mcpURL, "replay_request", map[string]any{"source_round_trip_id": 1})
	a.Is(true, limited.IsError)
	a.Is(true, strings.Contains(limited.Content[0].Text, "rate limit"))

	// 6. Human approval guardrail pauses mutating POST in Intercept queue until approved.
	ag.SetGuardrails(ui.AgentGuardrails{
		ActiveRequestsEnabled:      true,
		EnforceScope:               true,
		MaxRequestsPerMin:          100,
		RequireApprovalForMutating: true,
	})
	approvedCh := make(chan callRes, 1)
	go func() {
		approvedCh <- callTool(t, mcpURL, "replay_request", map[string]any{
			"source_round_trip_id": 1,
			"body":                 `{"item":"needs-approval"}`,
		})
	}()
	deadline := time.Now().Add(3 * time.Second)
	for len(ie.State().Pending) == 0 && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond) //nolint:forbidigo // Short polling wait in test.
	}
	pending := ie.State().Pending
	a.Is(1, len(pending))
	a.No(ie.Resolve(ui.InterceptResolveRequest{
		ID:     pending[0].ID,
		Action: ui.InterceptActionForward,
	}))
	approvedRes := <-approvedCh
	a.Is(false, approvedRes.IsError)

	// 7. send_to_repeater + report_finding + list_findings.
	repRes := callTool(t, mcpURL, "send_to_repeater", map[string]any{
		"source_round_trip_id": 1,
		"name":                 "Agent Tab",
	})
	a.Is(false, repRes.IsError)
	a.Is(1, len(a.Do(rep.ListTabs(ctx))))

	findRes := callTool(t, mcpURL, "report_finding", map[string]any{
		"title":        "Potential IDOR",
		"severity":     "high",
		"summary":      "Order ID is guessable",
		"evidence_ids": []int{1, 2},
		"agent_name":   "claude",
	})
	a.Is(false, findRes.IsError)

	listFind := callTool(t, mcpURL, "list_findings", map[string]any{"severity": "high"})
	a.Is(false, listFind.IsError)
	a.Is(true, strings.Contains(listFind.Content[0].Text, "Potential IDOR"))

	// 8. fuzz_request MCP tool enforces RequireApprovalForMutating and rate limits.
	mutFuzz := callTool(t, mcpURL, "fuzz_request", map[string]any{
		"scheme":      "https",
		"host":        strings.TrimPrefix(remote, "https://"),
		"raw_request": "POST /api/§item§ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
		"payloads":    []string{"one"},
	})
	a.Is(true, mutFuzz.IsError)
	a.Is(true, strings.Contains(mutFuzz.Content[0].Text, "RequireApprovalForMutating"))

	// add_rewrite_rule is also blocked while RequireApprovalForMutating is enabled.
	blockedRW := callTool(t, mcpURL, "add_rewrite_rule", map[string]any{
		"phase":       "request",
		"target":      "header",
		"replacement": "X-MCP-Blocked: 1",
	})
	a.Is(true, blockedRW.IsError)
	a.Is(true, strings.Contains(blockedRW.Content[0].Text, "RequireApprovalForMutating"))

	fuzzRes := callTool(t, mcpURL, "fuzz_request", map[string]any{
		"scheme":               "https",
		"host":                 strings.TrimPrefix(remote, "https://"),
		"raw_request":          "GET /api/§item§ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
		"payloads":             []string{"one", "two"},
		"max_requests_per_sec": 100,
	})
	a.Is(false, fuzzRes.IsError)
	a.Is(true, strings.Contains(fuzzRes.Content[0].Text, `"total": 2`))

	// 9. diff_entries, add_rewrite_rule (with RequireApprovalForMutating disabled), and list_rewrite_rules.
	ag.SetGuardrails(ui.AgentGuardrails{
		ActiveRequestsEnabled:      true,
		EnforceScope:               true,
		MaxRequestsPerMin:          100,
		RequireApprovalForMutating: false,
	})
	diffRes := callTool(t, mcpURL, "diff_entries", map[string]any{
		"id_a": 1,
		"id_b": 2,
	})
	a.Is(false, diffRes.IsError)
	a.Is(true, strings.Contains(diffRes.Content[0].Text, `"ID1": 1`))

	addRW := callTool(t, mcpURL, "add_rewrite_rule", map[string]any{
		"phase":       "request",
		"target":      "header",
		"replacement": "X-MCP-Rule: 1",
		"comment":     "added by agent",
	})
	a.Is(false, addRW.IsError)

	listRW := callTool(t, mcpURL, "list_rewrite_rules", map[string]any{})
	a.Is(false, listRW.IsError)
	a.Is(true, strings.Contains(listRW.Content[0].Text, "X-MCP-Rule: 1"))

	// Control-plane self-SSRF is blocked unconditionally.
	ag.SetBlockedAuthorities(strings.TrimPrefix(apiSrv.URL, "http://"))
	selfSSRF := callTool(t, mcpURL, "replay_request", map[string]any{
		"scheme":      "http",
		"host":        strings.TrimPrefix(apiSrv.URL, "http://"),
		"raw_request": "GET /api/session HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
	})
	a.Is(true, selfSSRF.IsError)
	a.Is(true, strings.Contains(selfSSRF.Content[0].Text, "control plane"))

	// 10. Stdio bridge forwards JSON-RPC lines cleanly to /mcp.
	stdioIn := strings.NewReader(`{"jsonrpc":"2.0","id":99,"method":"ping"}` + "\n")
	var stdioOut bytes.Buffer
	a.No(mcp.ServeStdioBridge(ctx, apiSrv.URL, stdioIn, &stdioOut))
	a.Is(true, strings.Contains(stdioOut.String(), `"id":99`))
}
