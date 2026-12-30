// Package mcp implements a vanilla-Go Model Context Protocol (MCP) server
// over Streamable HTTP (/mcp) and a stdio bridge (wapty mcp) for AI agents.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/empijei/web-proxy/agent"
	"github.com/empijei/web-proxy/collab"
	"github.com/empijei/web-proxy/fuzzer"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/repeater"
	"github.com/empijei/web-proxy/rewrite"
	"github.com/empijei/web-proxy/scope"
	"github.com/empijei/web-proxy/ui"
)

const (
	jsonRPCVersion       = "2.0"
	protocolVersion      = "2025-03-26"
	serverName           = "wapty"
	serverVersion        = "0.6.0"
	defaultMaxBodyBytes  = 4096
	maxToolBodyBytes     = 1024 * 1024
	defaultSearchLimit   = 50
	rpcErrParse          = -32700
	rpcErrInvalidRequest = -32600
	rpcErrMethodNotFound = -32601
	rpcErrInvalidParams  = -32602
	maxStdioLineBytes    = 4 * 1024 * 1024

	schemaKeyType     = "type"
	schemaTypeObject  = "object"
	schemaTypeString  = "string"
	schemaTypeInteger = "integer"
	schemaTypeBoolean = "boolean"
	schemaTypeArray   = "array"
	argAgentName      = "agent_name"
	argSeverity       = "severity"
	argHost           = "host"
	argScheme         = "scheme"
	argPort           = "port"
	argRawRequest     = "raw_request"
	variantEdited     = "edited"
)

// Server serves Wapty's AI agent tools over the Model Context Protocol (JSON-RPC 2.0).
type Server struct {
	rec     *history.Recorder
	scope   *scope.Manager
	rep     *repeater.Service
	collab  *collab.Service
	agent   *agent.Service
	fuzzer  *fuzzer.Service
	rewrite *rewrite.Engine
}

// NewServer constructs an MCP server wired directly to Wapty's backend services.
func NewServer(rec *history.Recorder, sm *scope.Manager, rep *repeater.Service, col *collab.Service, ag *agent.Service) *Server {
	return &Server{
		rec:    rec,
		scope:  sm,
		rep:    rep,
		collab: col,
		agent:  ag,
	}
}

// SetFuzzer attaches the fuzzer service so the fuzz_request MCP tool is enabled.
func (s *Server) SetFuzzer(fz *fuzzer.Service) {
	s.fuzzer = fz
}

// SetRewrite attaches the Match & Replace engine so rewrite MCP tools are enabled.
func (s *Server) SetRewrite(rw *rewrite.Engine) {
	s.rewrite = rw
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type toolCallResult struct {
	Content []toolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func schemaObj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{
		schemaKeyType: schemaTypeObject,
		"properties":  props,
	}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func schemaProp(typ, desc string) map[string]any {
	m := map[string]any{schemaKeyType: typ}
	if desc != "" {
		m["description"] = desc
	}
	return m
}

func schemaEnum(vals []string, desc string) map[string]any {
	m := schemaProp(schemaTypeString, desc)
	m["enum"] = vals
	return m
}

func schemaArray(itemType string) map[string]any {
	return map[string]any{
		schemaKeyType: schemaTypeArray,
		"items":       map[string]any{schemaKeyType: itemType},
	}
}

func (s *Server) toolDefinitions() []toolDefinition {
	severities := []string{"critical", "high", "medium", "low", "info"}
	return []toolDefinition{
		{
			Name:        "get_sitemap",
			Description: "Return a compact, token-efficient summary of observed hosts, paths, HTTP methods, status codes, content types, and query parameters from proxy history.",
			InputSchema: schemaObj(map[string]any{
				argHost:         schemaProp(schemaTypeString, "Optional host substring filter"),
				"in_scope_only": schemaProp(schemaTypeBoolean, "Only include endpoints matching Target Scope"),
			}),
		},
		{
			Name:        "search_history",
			Description: "Search stored proxy history metadata (and request/response bodies via query) with optional scope, host, method, status, content-type, and tag filters.",
			InputSchema: schemaObj(map[string]any{
				argHost:         schemaProp(schemaTypeString, ""),
				"method":        schemaProp(schemaTypeString, ""),
				"status_min":    schemaProp(schemaTypeInteger, ""),
				"status_max":    schemaProp(schemaTypeInteger, ""),
				"content_type":  schemaProp(schemaTypeString, ""),
				"query":         schemaProp(schemaTypeString, "Substring to search across URL, headers, and bodies"),
				"tag":           schemaProp(schemaTypeString, "Only return entries annotated with this tag"),
				"in_scope_only": schemaProp(schemaTypeBoolean, ""),
				"after_id":      schemaProp(schemaTypeInteger, ""),
				"limit":         schemaProp(schemaTypeInteger, "Max results (default 50)"),
			}),
		},
		{
			Name:        "get_entry",
			Description: "Fetch a specific history entry by round_trip_id with context-safe controls (headers_only, max_body_bytes, original vs edited).",
			InputSchema: schemaObj(map[string]any{
				"round_trip_id":  schemaProp(schemaTypeInteger, ""),
				"headers_only":   schemaProp(schemaTypeBoolean, "Omit request and response bodies"),
				"max_body_bytes": schemaProp(schemaTypeInteger, "Max bytes per body (default 4096)"),
				"variant":        schemaEnum([]string{"original", variantEdited}, "Which version to return (default original)"),
			}, "round_trip_id"),
		},
		{
			Name:        "list_scope",
			Description: "List configured Target Scope include/exclude rules and whether out-of-scope traffic is skipped.",
			InputSchema: schemaObj(map[string]any{}),
		},
		{
			Name:        "list_findings",
			Description: "List recorded security findings (human and AI-reported), optionally filtered by severity or status.",
			InputSchema: schemaObj(map[string]any{
				argSeverity: schemaEnum(severities, ""),
				"status":    schemaEnum([]string{"open", "confirmed", "false_positive"}, ""),
			}),
		},
		{
			Name: "replay_request",
			Description: "Replay a historical request (with optional method/path/header/body overrides) or a raw HTTP request. " +
				"Guarded by Wapty scope lock, rate limit, and optional human approval. Recorded in History under agent:<name>.",
			InputSchema: schemaObj(map[string]any{
				"source_round_trip_id": schemaProp(schemaTypeInteger, ""),
				argScheme:              schemaEnum([]string{"http", "https"}, ""),
				argHost:                schemaProp(schemaTypeString, ""),
				argPort:                schemaProp(schemaTypeInteger, ""),
				"method":               schemaProp(schemaTypeString, ""),
				"path":                 schemaProp(schemaTypeString, ""),
				"set_headers":          map[string]any{schemaKeyType: schemaTypeObject, "additionalProperties": schemaProp(schemaTypeString, "")},
				"remove_headers":       schemaArray(schemaTypeString),
				"body":                 schemaProp(schemaTypeString, ""),
				argRawRequest:          schemaProp(schemaTypeString, ""),
				"follow_redirects":     schemaProp(schemaTypeBoolean, ""),
				"max_response_bytes":   schemaProp(schemaTypeInteger, ""),
				argAgentName:           schemaProp(schemaTypeString, ""),
			}),
		},
		{
			Name:        "send_to_repeater",
			Description: "Create a pre-populated Repeater tab in the Wapty UI for a human operator to inspect, tweak, or send.",
			InputSchema: schemaObj(map[string]any{
				"source_round_trip_id": schemaProp(schemaTypeInteger, ""),
				"name":                 schemaProp(schemaTypeString, ""),
				argScheme:              schemaProp(schemaTypeString, ""),
				argHost:                schemaProp(schemaTypeString, ""),
				argPort:                schemaProp(schemaTypeInteger, ""),
				argRawRequest:          schemaProp(schemaTypeString, ""),
			}),
		},
		{
			Name:        "annotate_entry",
			Description: "Attach tags, notes, and an optional highlight color to a History RoundTripID. Updates the Wapty UI live.",
			InputSchema: schemaObj(map[string]any{
				"round_trip_id": schemaProp(schemaTypeInteger, ""),
				"tags":          schemaArray(schemaTypeString),
				"note":          schemaProp(schemaTypeString, ""),
				"color":         schemaProp(schemaTypeString, "Optional highlight color (e.g. yellow, red, green, blue)"),
				argAgentName:    schemaProp(schemaTypeString, ""),
			}, "round_trip_id"),
		},
		{
			Name:        "report_finding",
			Description: "Report a suspected security vulnerability linked to History RoundTripID evidence. Appears live in the Wapty Findings tab.",
			InputSchema: schemaObj(map[string]any{
				"title":         schemaProp(schemaTypeString, ""),
				argSeverity:     schemaEnum(severities, ""),
				"summary":       schemaProp(schemaTypeString, ""),
				"evidence_ids":  schemaArray(schemaTypeInteger),
				"repro_request": schemaProp(schemaTypeString, ""),
				argAgentName:    schemaProp(schemaTypeString, ""),
			}, "title", argSeverity),
		},
		{
			Name: "fuzz_request",
			Description: "Run a bounded, scope-locked parameterized fuzz sweep replacing §marker§ placeholders in raw_request " +
				"using custom payloads, a built-in wordlist (common-paths, sqli-basic, xss-basic, auth-bypass), or a numeric range.",
			InputSchema: schemaObj(map[string]any{
				argScheme:              schemaEnum([]string{"http", "https"}, ""),
				argHost:                schemaProp(schemaTypeString, ""),
				argPort:                schemaProp(schemaTypeInteger, ""),
				argRawRequest:          schemaProp(schemaTypeString, "Raw HTTP request containing §marker§"),
				"payloads":             schemaArray(schemaTypeString),
				"wordlist":             schemaProp(schemaTypeString, "Built-in wordlist name or 'numbers'"),
				"range_start":          schemaProp(schemaTypeInteger, ""),
				"range_end":            schemaProp(schemaTypeInteger, ""),
				"concurrency":          schemaProp(schemaTypeInteger, ""),
				"max_requests_per_sec": schemaProp(schemaTypeInteger, ""),
			}, argHost, argRawRequest),
		},
		{
			Name:        "diff_entries",
			Description: "Compare two recorded History entries by round_trip_id and return a compact status, header, and unified body diff.",
			InputSchema: schemaObj(map[string]any{
				"id_a":    schemaProp(schemaTypeInteger, "First RoundTripID"),
				"id_b":    schemaProp(schemaTypeInteger, "Second RoundTripID"),
				"variant": schemaEnum([]string{"original", variantEdited}, "Compare original or edited payloads (default original)"),
			}, "id_a", "id_b"),
		},
		{
			Name:        "list_rewrite_rules",
			Description: "List configured Match & Replace rewrite rules applied to proxied traffic.",
			InputSchema: schemaObj(map[string]any{}),
		},
		{
			Name:        "add_rewrite_rule",
			Description: "Add a Match & Replace rule for request/response headers or bodies (requires active agent requests enabled).",
			InputSchema: schemaObj(map[string]any{
				"phase":         schemaEnum([]string{"request", "response"}, ""),
				"target":        schemaEnum([]string{"header", "body"}, ""),
				"is_regex":      schemaProp(schemaTypeBoolean, ""),
				"match_pattern": schemaProp(schemaTypeString, "Empty on header rules to inject/set a header"),
				"replacement":   schemaProp(schemaTypeString, "Empty on header rules to strip matched headers"),
				"comment":       schemaProp(schemaTypeString, ""),
			}),
		},
	}
}

// handleRPC processes a single JSON-RPC 2.0 MCP message.
// Notifications (no ID) return nil, true to signal HTTP 202 / no response body.
func (s *Server) handleRPC(ctx context.Context, raw []byte) (*rpcResponse, bool) {
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			Error:   &rpcError{Code: rpcErrParse, Message: "invalid JSON: " + err.Error()},
		}, false
	}
	if req.JSONRPC != jsonRPCVersion || req.Method == "" {
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Error:   &rpcError{Code: rpcErrInvalidRequest, Message: "invalid JSON-RPC 2.0 request"},
		}, false
	}
	isNotification := len(bytes.TrimSpace(req.ID)) == 0 || string(bytes.TrimSpace(req.ID)) == "null"
	if strings.HasPrefix(req.Method, "notifications/") && isNotification {
		return nil, true
	}

	switch req.Method {
	case "initialize":
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": protocolVersion,
				"capabilities": map[string]any{
					"tools": map[string]any{"listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":    serverName,
					"version": serverVersion,
				},
			},
		}, false
	case "ping":
		return &rpcResponse{JSONRPC: jsonRPCVersion, ID: req.ID, Result: map[string]any{}}, false
	case "tools/list":
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Result:  map[string]any{"tools": s.toolDefinitions()},
		}, false
	case "tools/call":
		var p toolCallParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return &rpcResponse{
				JSONRPC: jsonRPCVersion,
				ID:      req.ID,
				Error:   &rpcError{Code: rpcErrInvalidParams, Message: "invalid tools/call params: " + err.Error()},
			}, false
		}
		res := s.callTool(ctx, p.Name, p.Arguments)
		return &rpcResponse{JSONRPC: jsonRPCVersion, ID: req.ID, Result: res}, false
	default:
		if isNotification {
			return nil, true
		}
		return &rpcResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Error:   &rpcError{Code: rpcErrMethodNotFound, Message: fmt.Sprintf("unknown method %q", req.Method)},
		}, false
	}
}

func okJSON(v any) toolCallResult {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return errResult(err)
	}
	return toolCallResult{
		Content: []toolContent{{Type: "text", Text: string(b)}},
	}
}

func errResult(err error) toolCallResult {
	return toolCallResult{
		IsError: true,
		Content: []toolContent{{Type: "text", Text: err.Error()}},
	}
}

func formatBoundedHTTP(raw string, headersOnly bool, maxBodyBytes int) (headers, body string, truncated, isBinary bool) {
	head, b, _ := strings.Cut(raw, "\r\n\r\n")
	if b == "" && strings.Contains(raw, "\n\n") {
		head, b, _ = strings.Cut(raw, "\n\n")
	}
	if headersOnly || b == "" {
		return head, "", false, false
	}
	if !utf8.ValidString(b) || strings.ContainsRune(b, '\x00') {
		return head, fmt.Sprintf("<binary body: %d bytes>", len(b)), len(b) > maxBodyBytes, true
	}
	if len(b) > maxBodyBytes {
		return head, b[:maxBodyBytes], true, false
	}
	return head, b, false, false
}

func (s *Server) callTool(ctx context.Context, name string, args json.RawMessage) toolCallResult {
	if len(bytes.TrimSpace(args)) == 0 {
		args = []byte("{}")
	}
	switch name {
	case "get_sitemap":
		return s.toolGetSitemap(ctx, args)
	case "search_history":
		return s.toolSearchHistory(ctx, args)
	case "get_entry":
		return s.toolGetEntry(ctx, args)
	case "list_scope":
		return s.toolListScope()
	case "list_findings":
		return s.toolListFindings(ctx, args)
	case "replay_request":
		return s.toolReplayRequest(ctx, args)
	case "send_to_repeater":
		return s.toolSendToRepeater(ctx, args)
	case "annotate_entry":
		return s.toolAnnotateEntry(ctx, args)
	case "report_finding":
		return s.toolReportFinding(ctx, args)
	case "fuzz_request":
		return s.toolFuzzRequest(ctx, args)
	case "diff_entries":
		return s.toolDiffEntries(ctx, args)
	case "list_rewrite_rules":
		return s.toolListRewriteRules()
	case "add_rewrite_rule":
		return s.toolAddRewriteRule(ctx, args)
	default:
		return errResult(fmt.Errorf("unknown tool %q", name))
	}
}

func (s *Server) toolGetSitemap(ctx context.Context, args json.RawMessage) toolCallResult {
	var in struct {
		Host        string `json:"host"`
		InScopeOnly bool   `json:"in_scope_only"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}
	res, err := s.rec.Sitemap(ctx, ui.HistorySitemapRequest{
		Host:        in.Host,
		InScopeOnly: in.InScopeOnly,
	})
	if err != nil {
		return errResult(err)
	}
	return okJSON(res)
}

func (s *Server) toolSearchHistory(ctx context.Context, args json.RawMessage) toolCallResult {
	var in struct {
		Host        string         `json:"host"`
		Method      string         `json:"method"`
		StatusMin   int            `json:"status_min"`
		StatusMax   int            `json:"status_max"`
		ContentType string         `json:"content_type"`
		Query       string         `json:"query"`
		Tag         string         `json:"tag"`
		InScopeOnly bool           `json:"in_scope_only"`
		AfterID     ui.RoundTripID `json:"after_id"`
		Limit       int            `json:"limit"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}
	if in.Limit <= 0 {
		in.Limit = defaultSearchLimit
	}
	res, err := s.rec.Search(ctx, ui.HistorySearchRequest{
		Host:        in.Host,
		Method:      in.Method,
		StatusMin:   in.StatusMin,
		StatusMax:   in.StatusMax,
		ContentType: in.ContentType,
		Query:       in.Query,
		InScopeOnly: in.InScopeOnly,
		AfterID:     in.AfterID,
		Limit:       in.Limit,
	})
	if err != nil {
		return errResult(err)
	}

	annMap := map[ui.RoundTripID]ui.Annotation{}
	if s.collab != nil {
		if snap, err := s.collab.ListAnnotations(ctx); err == nil {
			for _, a := range snap.Annotations {
				annMap[a.RoundTripID] = a
			}
		}
	}

	type searchItem struct {
		ui.HistoryMetadataResponse
		Tags []string `json:"Tags,omitempty"`
		Note string   `json:"Note,omitempty"`
	}
	tagFilter := strings.TrimSpace(in.Tag)
	items := make([]searchItem, 0, len(res.Entries))
	for _, e := range res.Entries {
		ann := annMap[e.ID]
		if tagFilter != "" && !slices.Contains(ann.Tags, tagFilter) {
			continue
		}
		items = append(items, searchItem{
			HistoryMetadataResponse: e,
			Tags:                    ann.Tags,
			Note:                    ann.Note,
		})
	}
	return okJSON(map[string]any{
		"entries":  items,
		"has_more": res.HasMore,
	})
}

func (s *Server) toolGetEntry(ctx context.Context, args json.RawMessage) toolCallResult {
	var in struct {
		RoundTripID  ui.RoundTripID `json:"round_trip_id"`
		HeadersOnly  bool           `json:"headers_only"`
		MaxBodyBytes int            `json:"max_body_bytes"`
		Variant      string         `json:"variant"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}
	if in.RoundTripID == 0 {
		return errResult(errors.New("round_trip_id is required"))
	}
	if in.MaxBodyBytes <= 0 {
		in.MaxBodyBytes = defaultMaxBodyBytes
	}
	if in.MaxBodyBytes > maxToolBodyBytes {
		in.MaxBodyBytes = maxToolBodyBytes
	}
	entry, err := s.rec.Get(ctx, in.RoundTripID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errResult(fmt.Errorf("entry %d not found", in.RoundTripID))
		}
		return errResult(err)
	}
	rawReq := entry.OriginalRequest()
	rawResp := entry.OriginalResponse()
	if in.Variant == "edited" {
		if entry.Metadata.RequestEdited && entry.EditedRequest() != "" {
			rawReq = entry.EditedRequest()
		}
		if entry.Metadata.ResponseEdited && entry.EditedResponse() != "" {
			rawResp = entry.EditedResponse()
		}
	}
	reqH, reqB, reqTrunc, reqBin := formatBoundedHTTP(rawReq, in.HeadersOnly, in.MaxBodyBytes)
	respH, respB, respTrunc, respBin := formatBoundedHTTP(rawResp, in.HeadersOnly, in.MaxBodyBytes)

	return okJSON(map[string]any{
		"metadata":           entry.Metadata,
		"request_headers":    reqH,
		"request_body":       reqB,
		"request_truncated":  reqTrunc,
		"request_binary":     reqBin,
		"response_headers":   respH,
		"response_body":      respB,
		"response_truncated": respTrunc,
		"response_binary":    respBin,
	})
}

func (s *Server) toolListScope() toolCallResult {
	if s.scope == nil {
		return okJSON(ui.ScopeListResponse{Rules: []ui.ScopeRule{}})
	}
	return okJSON(ui.ScopeListResponse{
		Rules:             s.scope.List(),
		RecordInScopeOnly: s.scope.RecordInScopeOnly(),
		SkipStaticAssets:  s.scope.SkipStaticAssets(),
	})
}

func (s *Server) toolListFindings(ctx context.Context, args json.RawMessage) toolCallResult {
	if s.collab == nil {
		return okJSON(map[string]any{"findings": []ui.Finding{}})
	}
	var in struct {
		Severity string `json:"severity"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}
	snap, err := s.collab.ListFindings(ctx)
	if err != nil {
		return errResult(err)
	}
	out := make([]ui.Finding, 0, len(snap.Findings))
	for _, f := range snap.Findings {
		if in.Severity != "" && !strings.EqualFold(f.Severity, in.Severity) {
			continue
		}
		if in.Status != "" && !strings.EqualFold(f.Status, in.Status) {
			continue
		}
		out = append(out, f)
	}
	return okJSON(map[string]any{"findings": out})
}

func (s *Server) toolReplayRequest(ctx context.Context, args json.RawMessage) toolCallResult {
	if s.agent == nil {
		return errResult(errors.New("agent replay service not configured"))
	}
	var in struct {
		SourceRoundTripID ui.RoundTripID    `json:"source_round_trip_id"`
		Scheme            string            `json:"scheme"`
		Host              string            `json:"host"`
		Port              int               `json:"port"`
		Method            string            `json:"method"`
		Path              string            `json:"path"`
		SetHeaders        map[string]string `json:"set_headers"`
		RemoveHeaders     []string          `json:"remove_headers"`
		Body              *string           `json:"body"`
		RawRequest        string            `json:"raw_request"`
		FollowRedirects   bool              `json:"follow_redirects"`
		MaxResponseBytes  int               `json:"max_response_bytes"`
		AgentName         string            `json:"agent_name"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}
	res, err := s.agent.Replay(ctx, ui.AgentReplayRequest{
		SourceRoundTripID: in.SourceRoundTripID,
		Scheme:            in.Scheme,
		Host:              in.Host,
		Port:              in.Port,
		Method:            in.Method,
		Path:              in.Path,
		SetHeaders:        in.SetHeaders,
		RemoveHeaders:     in.RemoveHeaders,
		Body:              in.Body,
		RawRequest:        in.RawRequest,
		FollowRedirects:   in.FollowRedirects,
		MaxResponseBytes:  in.MaxResponseBytes,
		AgentName:         in.AgentName,
	})
	if err != nil {
		return errResult(err)
	}
	return okJSON(res)
}

func (s *Server) toolSendToRepeater(ctx context.Context, args json.RawMessage) toolCallResult {
	if s.rep == nil {
		return errResult(errors.New("repeater service not configured"))
	}
	var in struct {
		SourceRoundTripID ui.RoundTripID `json:"source_round_trip_id"`
		Name              string         `json:"name"`
		Scheme            string         `json:"scheme"`
		Host              string         `json:"host"`
		Port              int            `json:"port"`
		RawRequest        string         `json:"raw_request"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}
	if in.Host != "" {
		authority := in.Host
		if in.Port > 0 && !strings.Contains(authority, ":") {
			authority = fmt.Sprintf("%s:%d", authority, in.Port)
		}
		if s.rep.IsBlockedAuthority(in.Scheme, authority) || (s.agent != nil && s.agent.IsBlockedAuthority(in.Scheme, authority)) {
			return errResult(fmt.Errorf("target %s matches Wapty's own control plane and is blocked", authority))
		}
	}
	tab, err := s.rep.CreateTab(ctx, ui.RepeaterCreateTabRequest{
		SourceRoundTripID: in.SourceRoundTripID,
		Name:              in.Name,
		Scheme:            in.Scheme,
		Host:              in.Host,
		Port:              in.Port,
		RawRequest:        in.RawRequest,
	})
	if err != nil {
		return errResult(err)
	}
	return okJSON(tab)
}

func (s *Server) toolAnnotateEntry(ctx context.Context, args json.RawMessage) toolCallResult {
	if s.collab == nil {
		return errResult(errors.New("collaboration service not configured"))
	}
	var in struct {
		RoundTripID ui.RoundTripID `json:"round_trip_id"`
		Tags        []string       `json:"tags"`
		Note        string         `json:"note"`
		Color       string         `json:"color"`
		AgentName   string         `json:"agent_name"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}
	author := strings.TrimSpace(in.AgentName)
	if author == "" {
		author = "agent:mcp"
	} else if !strings.HasPrefix(author, "agent:") {
		author = "agent:" + author
	}
	ann, err := s.collab.UpsertAnnotation(ctx, ui.AnnotationUpsertRequest{
		RoundTripID: in.RoundTripID,
		Tags:        in.Tags,
		Note:        in.Note,
		Color:       in.Color,
		Author:      author,
	})
	if err != nil {
		return errResult(err)
	}
	return okJSON(ann)
}

func (s *Server) toolReportFinding(ctx context.Context, args json.RawMessage) toolCallResult {
	if s.collab == nil {
		return errResult(errors.New("collaboration service not configured"))
	}
	var in struct {
		Title        string           `json:"title"`
		Severity     string           `json:"severity"`
		Summary      string           `json:"summary"`
		EvidenceIDs  []ui.RoundTripID `json:"evidence_ids"`
		ReproRequest string           `json:"repro_request"`
		AgentName    string           `json:"agent_name"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}
	author := strings.TrimSpace(in.AgentName)
	if author == "" {
		author = "agent:mcp"
	} else if !strings.HasPrefix(author, "agent:") {
		author = "agent:" + author
	}
	f, err := s.collab.CreateFinding(ctx, ui.FindingCreateRequest{
		Title:        in.Title,
		Severity:     in.Severity,
		Summary:      in.Summary,
		EvidenceIDs:  in.EvidenceIDs,
		ReproRequest: in.ReproRequest,
		Author:       author,
	})
	if err != nil {
		return errResult(err)
	}
	return okJSON(f)
}

func isMutatingMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

func (s *Server) toolFuzzRequest(ctx context.Context, args json.RawMessage) toolCallResult {
	if s.fuzzer == nil {
		return errResult(errors.New("fuzzer service not configured"))
	}
	var in struct {
		Scheme            string   `json:"scheme"`
		Host              string   `json:"host"`
		Port              int      `json:"port"`
		RawRequest        string   `json:"raw_request"`
		Payloads          []string `json:"payloads"`
		Wordlist          string   `json:"wordlist"`
		RangeStart        int      `json:"range_start"`
		RangeEnd          int      `json:"range_end"`
		Concurrency       int      `json:"concurrency"`
		MaxRequestsPerSec int      `json:"max_requests_per_sec"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}

	enforceScope := true
	fuzzReq := ui.FuzzerRunRequest{
		Scheme:            in.Scheme,
		Host:              in.Host,
		Port:              in.Port,
		RawRequest:        in.RawRequest,
		Payloads:          in.Payloads,
		Wordlist:          in.Wordlist,
		RangeStart:        in.RangeStart,
		RangeEnd:          in.RangeEnd,
		Concurrency:       in.Concurrency,
		MaxRequestsPerSec: in.MaxRequestsPerSec,
	}
	if s.agent != nil {
		g := s.agent.Guardrails()
		if !g.ActiveRequestsEnabled {
			return errResult(errors.New("agent active requests are disabled in Wapty guardrails"))
		}
		enforceScope = g.EnforceScope
		if g.RequireApprovalForMutating && isMutatingMethod(fuzzer.TemplateMethod(in.RawRequest)) {
			return errResult(errors.New("fuzz_request with mutating HTTP method is blocked while RequireApprovalForMutating is enabled"))
		}
		payloads, err := fuzzer.ResolvePayloads(fuzzReq)
		if err != nil {
			return errResult(err)
		}
		if err := s.agent.CheckRateLimitN(len(payloads)); err != nil {
			return errResult(err)
		}
	}
	fuzzReq.EnforceScope = enforceScope

	results, err := s.fuzzer.RunSync(ctx, fuzzReq)
	if err != nil {
		return errResult(err)
	}
	// Strip full raw responses in summary so agent context stays compact.
	type compactResult struct {
		Index         int    `json:"index"`
		Payload       string `json:"payload"`
		StatusCode    int    `json:"status_code"`
		ResponseBytes int64  `json:"response_bytes"`
		LengthDelta   int64  `json:"length_delta"`
		DurationMS    int64  `json:"duration_ms"`
		Interesting   bool   `json:"interesting"`
		Error         string `json:"error,omitempty"`
	}
	compact := make([]compactResult, len(results))
	interestingCount := 0
	for i, r := range results {
		if r.Interesting {
			interestingCount++
		}
		compact[i] = compactResult{
			Index:         r.Index,
			Payload:       r.Payload,
			StatusCode:    r.StatusCode,
			ResponseBytes: r.ResponseBytes,
			LengthDelta:   r.LengthDelta,
			DurationMS:    r.DurationMS,
			Interesting:   r.Interesting,
			Error:         r.Error,
		}
	}
	return okJSON(map[string]any{
		"total":       len(compact),
		"interesting": interestingCount,
		"results":     compact,
	})
}

func (s *Server) toolDiffEntries(ctx context.Context, args json.RawMessage) toolCallResult {
	var in struct {
		IDA     ui.RoundTripID `json:"id_a"`
		IDB     ui.RoundTripID `json:"id_b"`
		Variant string         `json:"variant"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}
	a, err := s.rec.Get(ctx, in.IDA)
	if err != nil {
		return errResult(fmt.Errorf("load entry %d: %w", in.IDA, err))
	}
	b, err := s.rec.Get(ctx, in.IDB)
	if err != nil {
		return errResult(fmt.Errorf("load entry %d: %w", in.IDB, err))
	}
	return okJSON(history.CompareEntries(a, b, in.Variant))
}

func (s *Server) toolListRewriteRules() toolCallResult {
	if s.rewrite == nil {
		return errResult(errors.New("rewrite engine is not enabled on this server"))
	}
	return okJSON(ui.RewriteListResponse{Rules: s.rewrite.List()})
}

func (s *Server) toolAddRewriteRule(ctx context.Context, args json.RawMessage) toolCallResult {
	if s.rewrite == nil {
		return errResult(errors.New("rewrite engine is not enabled on this server"))
	}
	if s.agent != nil {
		g := s.agent.Guardrails()
		if !g.ActiveRequestsEnabled {
			return errResult(errors.New("agent active mutations are disabled by guardrails"))
		}
		if g.RequireApprovalForMutating {
			return errResult(errors.New("add_rewrite_rule is blocked while RequireApprovalForMutating is enabled"))
		}
	}
	var in struct {
		Phase        string `json:"phase"`
		Target       string `json:"target"`
		IsRegex      bool   `json:"is_regex"`
		MatchPattern string `json:"match_pattern"`
		Replacement  string `json:"replacement"`
		Comment      string `json:"comment"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return errResult(err)
	}
	rule, err := s.rewrite.Add(ctx, ui.RewriteAddRequest{
		Phase:        in.Phase,
		Target:       in.Target,
		IsRegex:      in.IsRegex,
		MatchPattern: in.MatchPattern,
		Replacement:  in.Replacement,
		Comment:      in.Comment,
	})
	if err != nil {
		return errResult(err)
	}
	return okJSON(rule)
}

// Handler returns an http.Handler implementing MCP Streamable HTTP at /mcp.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
			return
		case http.MethodPost:
		default:
			w.Header().Set("Allow", "POST, DELETE")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxStdioLineBytes))
		if err != nil {
			http.Error(w, "read body failed", http.StatusBadRequest)
			return
		}
		resp, noContent := s.handleRPC(r.Context(), body)
		if noContent {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			http.Error(w, "encode response failed", http.StatusInternalServerError)
		}
	})
}

// ServeStdioBridge forwards newline-delimited JSON-RPC 2.0 messages between
// stdin/stdout and a running Wapty server's /mcp Streamable HTTP endpoint.
func ServeStdioBridge(ctx context.Context, uiOrigin string, in io.Reader, out io.Writer) error {
	return ServeStdioBridgeWithToken(ctx, uiOrigin, "", in, out)
}

// ServeStdioBridgeWithToken forwards stdio JSON-RPC messages to /mcp with an optional bearer token.
func ServeStdioBridgeWithToken(ctx context.Context, uiOrigin, bearerToken string, in io.Reader, out io.Writer) error {
	endpoint := strings.TrimRight(uiOrigin, "/") + ui.MCPPath
	client := &http.Client{}
	defer client.CloseIdleConnections()
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, defaultMaxBodyBytes), maxStdioLineBytes)

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(line))
		if err != nil {
			return fmt.Errorf("create mcp request: %w", err)
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Accept", "application/json")
		if bearerToken != "" {
			httpReq.Header.Set("Authorization", "Bearer "+bearerToken)
		}

		httpResp, err := client.Do(httpReq)
		if err != nil {
			errResp := rpcResponse{
				JSONRPC: jsonRPCVersion,
				Error:   &rpcError{Code: rpcErrInvalidRequest, Message: fmt.Sprintf("reach wapty at %s: %v", endpoint, err)},
			}
			if encErr := json.NewEncoder(out).Encode(errResp); encErr != nil {
				return fmt.Errorf("write mcp error response: %w", encErr)
			}
			continue
		}
		respBody, readErr := io.ReadAll(io.LimitReader(httpResp.Body, maxStdioLineBytes))
		_ = httpResp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("read mcp response: %w", readErr)
		}
		if httpResp.StatusCode == http.StatusAccepted || len(bytes.TrimSpace(respBody)) == 0 {
			continue
		}
		if _, err := out.Write(append(bytes.TrimRight(respBody, "\r\n"), '\n')); err != nil {
			return fmt.Errorf("write mcp stdout: %w", err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read mcp stdin: %w", err)
	}
	return nil
}
