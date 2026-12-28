// Package agent provides guarded HTTP replay and collaboration primitives for AI agents and scripts.
package agent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/empijei/srpc"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/intercept"
	"github.com/empijei/web-proxy/scope"
	"github.com/empijei/web-proxy/ui"
)

const (
	defaultMaxReqPerMin     = 60
	defaultMaxResponseBytes = 4096
	maxReplayBodyBytes      = 16 * 1024 * 1024
	maxRedirectHops         = 10
	defaultReplayTimeout    = 15 * time.Second
	rateWindow              = time.Minute
)

// Service enforces guardrails on AI agent active requests and executes guarded replays.
type Service struct {
	rec     *history.Recorder
	scope   *scope.Manager
	inter   *intercept.Engine
	allocID func() ui.RoundTripID
	now     func() time.Time

	mu                 sync.Mutex
	guardrails         ui.AgentGuardrails
	reqTimes           []time.Time
	blockedAuthorities []string
}

// NewService constructs an agent Service with safe default guardrails
// (scope enforcement ON, 60 req/min rate limit, active requests enabled).
func NewService(rec *history.Recorder, sm *scope.Manager, ie *intercept.Engine, allocID func() ui.RoundTripID) *Service {
	return &Service{
		rec:     rec,
		scope:   sm,
		inter:   ie,
		allocID: allocID,
		now:     time.Now,
		guardrails: ui.AgentGuardrails{
			ActiveRequestsEnabled:      true,
			EnforceScope:               true,
			MaxRequestsPerMin:          defaultMaxReqPerMin,
			RequireApprovalForMutating: false,
		},
	}
}

// Guardrails returns the current agent guardrail configuration.
func (s *Service) Guardrails() ui.AgentGuardrails {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.guardrails
}

// SetGuardrails updates the agent guardrail configuration.
func (s *Service) SetGuardrails(g ui.AgentGuardrails) ui.AgentGuardrails {
	if g.MaxRequestsPerMin < 0 {
		g.MaxRequestsPerMin = 0
	}
	s.mu.Lock()
	s.guardrails = g
	s.mu.Unlock()
	return g
}

// SetBlockedAuthorities configures host:port listeners (such as Wapty's own UI and proxy servers)
// that AI agents are never permitted to target, preventing self-SSRF control-plane escalation.
func (s *Service) SetBlockedAuthorities(addrs ...string) {
	s.mu.Lock()
	s.blockedAuthorities = append([]string(nil), addrs...)
	s.mu.Unlock()
}

// IsBlockedAuthority reports whether authority targets one of the blocked control-plane listeners.
func (s *Service) IsBlockedAuthority(authority string) bool {
	s.mu.Lock()
	blocked := append([]string(nil), s.blockedAuthorities...)
	s.mu.Unlock()
	return matchesBlockedAuthority(authority, blocked)
}

func matchesBlockedAuthority(authority string, blocked []string) bool {
	if len(blocked) == 0 || strings.TrimSpace(authority) == "" {
		return false
	}
	targetHost, targetPort := splitHostPortLoose(authority)
	targetLoopback := isLoopbackOrWildcard(targetHost)
	for _, b := range blocked {
		bh, bp := splitHostPortLoose(b)
		if bp != "" && targetPort != "" && bp != targetPort {
			continue
		}
		if strings.EqualFold(targetHost, bh) {
			return true
		}
		if targetLoopback && isLoopbackOrWildcard(bh) && bp == targetPort {
			return true
		}
	}
	return false
}

func splitHostPortLoose(addr string) (host, port string) {
	trimmed := strings.TrimSpace(addr)
	if h, p, err := net.SplitHostPort(trimmed); err == nil {
		return strings.Trim(h, "[]"), p
	}
	return strings.Trim(trimmed, "[]"), ""
}

func isLoopbackOrWildcard(host string) bool {
	if strings.EqualFold(host, "localhost") || host == "0.0.0.0" || host == "::" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

// CheckRateLimitN reserves n request slots against the configured MaxRequestsPerMin guardrail.
func (s *Service) CheckRateLimitN(n int) error {
	if n <= 0 {
		n = 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	maxPerMin := s.guardrails.MaxRequestsPerMin
	if maxPerMin <= 0 {
		return nil
	}
	now := s.now()
	cutoff := now.Add(-rateWindow)
	kept := s.reqTimes[:0]
	for _, ts := range s.reqTimes {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	s.reqTimes = kept
	if len(s.reqTimes)+n > maxPerMin {
		return &srpc.WireError{
			Code: http.StatusTooManyRequests,
			Msg:  fmt.Sprintf("agent rate limit exceeded (%d requests/min)", maxPerMin),
		}
	}
	for range n {
		s.reqTimes = append(s.reqTimes, now)
	}
	return nil
}

func (s *Service) checkRateLimit(_ int) error {
	return s.CheckRateLimitN(1)
}

func isMutatingMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

func normalizeRawHTTP(raw string) []byte {
	var head, body string
	switch {
	case strings.Contains(raw, "\r\n\r\n"):
		head, body, _ = strings.Cut(raw, "\r\n\r\n")
	case strings.Contains(raw, "\n\n"):
		head, body, _ = strings.Cut(raw, "\n\n")
	default:
		head = strings.TrimRight(raw, "\r\n")
	}
	head = strings.ReplaceAll(head, "\r\n", "\n")
	lines := strings.Split(head, "\n")

	var buf bytes.Buffer
	for i, line := range lines {
		if i > 0 {
			lower := strings.ToLower(line)
			if strings.HasPrefix(lower, "content-length:") || strings.HasPrefix(lower, "transfer-encoding:") {
				continue
			}
			buf.WriteString("\r\n")
		}
		buf.WriteString(line)
	}
	if len(body) > 0 {
		buf.WriteString("\r\nContent-Length: ")
		buf.WriteString(strconv.Itoa(len(body)))
	}
	buf.WriteString("\r\n\r\n")
	buf.WriteString(body)
	return buf.Bytes()
}

func (s *Service) resolveSourceRequest(ctx context.Context, req ui.AgentReplayRequest) (rawReq, scheme, host string, err error) {
	rawReq = req.RawRequest
	scheme = strings.ToLower(strings.TrimSpace(req.Scheme))
	host = strings.TrimSpace(req.Host)
	if req.SourceRoundTripID == 0 || rawReq != "" || s.rec == nil {
		return rawReq, scheme, host, nil
	}
	entry, err := s.rec.Get(ctx, req.SourceRoundTripID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", "", &srpc.WireError{
				Code: http.StatusNotFound,
				Msg:  fmt.Sprintf("history entry %d not found", req.SourceRoundTripID),
			}
		}
		return "", "", "", err
	}
	rawReq = entry.OriginalRequest()
	if entry.Metadata.RequestEdited && entry.EditedRequest() != "" {
		rawReq = entry.EditedRequest()
	}
	if scheme == "" {
		scheme = entry.Metadata.Scheme
	}
	if host == "" {
		host = entry.Metadata.Host
	}
	return rawReq, scheme, host, nil
}

func applyRequestOverrides(parsed *http.Request, req ui.AgentReplayRequest, host string, bodyBytes []byte) (string, []byte) {
	if m := strings.ToUpper(strings.TrimSpace(req.Method)); m != "" {
		parsed.Method = m
	}
	if p := strings.TrimSpace(req.Path); p != "" {
		newPath, newQuery, _ := strings.Cut(p, "?")
		parsed.URL.Path = newPath
		parsed.URL.RawQuery = newQuery
	}
	for _, h := range req.RemoveHeaders {
		parsed.Header.Del(h)
	}
	for k, v := range req.SetHeaders {
		if strings.EqualFold(k, "Host") {
			parsed.Host = v
			if host == "" {
				host = v
			}
			continue
		}
		parsed.Header.Set(k, v)
	}
	if req.Body != nil {
		bodyBytes = []byte(*req.Body)
	}
	return host, bodyBytes
}

func (s *Service) buildRequest(ctx context.Context, req ui.AgentReplayRequest) (parsed *http.Request, scheme, authority string, bodyBytes []byte, err error) {
	rawReq, scheme, host, err := s.resolveSourceRequest(ctx, req)
	if err != nil {
		return nil, "", "", nil, err
	}
	if strings.TrimSpace(rawReq) == "" {
		return nil, "", "", nil, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  "either source_round_trip_id or raw_request is required",
		}
	}

	normalized := normalizeRawHTTP(rawReq)
	parsed, err = http.ReadRequest(bufio.NewReader(bytes.NewReader(normalized)))
	if err != nil {
		return nil, "", "", nil, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  fmt.Sprintf("parse request: %v", err),
		}
	}
	bodyBytes, err = io.ReadAll(io.LimitReader(parsed.Body, maxReplayBodyBytes))
	_ = parsed.Body.Close()
	if err != nil {
		return nil, "", "", nil, fmt.Errorf("read request body: %w", err)
	}

	host, bodyBytes = applyRequestOverrides(parsed, req, host, bodyBytes)

	if scheme != "http" && scheme != "https" {
		scheme = "https"
	}
	if host == "" {
		host = parsed.Host
	}
	if host == "" {
		return nil, "", "", nil, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  "target host is required",
		}
	}
	authority = host
	if req.Port > 0 {
		h := host
		if stripped, _, splitErr := net.SplitHostPort(host); splitErr == nil {
			h = stripped
		}
		authority = net.JoinHostPort(h, strconv.Itoa(req.Port))
	}

	parsed.URL.Scheme = scheme
	parsed.URL.Host = authority
	parsed.RequestURI = ""
	if parsed.Host == "" {
		parsed.Host = authority
	}
	parsed.TransferEncoding = nil
	parsed.Header.Del("Transfer-Encoding")
	if len(bodyBytes) > 0 {
		parsed.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		parsed.ContentLength = int64(len(bodyBytes))
		parsed.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))
	} else {
		parsed.Body = http.NoBody
		parsed.ContentLength = 0
		parsed.Header.Del("Content-Length")
	}
	return parsed, scheme, authority, bodyBytes, nil
}

func (s *Service) newReplayClient(req ui.AgentReplayRequest, g ui.AgentGuardrails) *http.Client {
	client := &http.Client{
		Timeout: defaultReplayTimeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true, //nolint:gosec // Pentesting replay supports self-signed targets.
			},
		},
	}
	if !req.FollowRedirects {
		client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
		return client
	}
	client.CheckRedirect = func(nextReq *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirectHops {
			return errors.New("stopped after 10 redirects")
		}
		if s.IsBlockedAuthority(nextReq.URL.Host) {
			return fmt.Errorf("redirect target %s matches Wapty's own control plane and is blocked", nextReq.URL.Host)
		}
		if g.EnforceScope && s.scope != nil && !s.scope.InScopeStrict(nextReq.URL.Scheme, nextReq.URL.Host, nextReq.URL.Path) {
			return fmt.Errorf("redirect target %s is out of scope", nextReq.URL.String())
		}
		return nil
	}
	return client
}

// Replay executes a guarded HTTP request on behalf of an AI agent and records
// it into SQLite history under ProxyName = "agent:<name>".
func (s *Service) Replay(ctx context.Context, req ui.AgentReplayRequest) (ui.AgentReplayResponse, error) {
	g := s.Guardrails()
	if !g.ActiveRequestsEnabled {
		return ui.AgentReplayResponse{}, &srpc.WireError{
			Code: http.StatusForbidden,
			Msg:  "agent active requests are disabled in Wapty guardrails",
		}
	}

	parsed, scheme, authority, bodyBytes, err := s.buildRequest(ctx, req)
	if err != nil {
		return ui.AgentReplayResponse{}, err
	}

	if s.IsBlockedAuthority(authority) {
		return ui.AgentReplayResponse{}, &srpc.WireError{
			Code: http.StatusForbidden,
			Msg:  fmt.Sprintf("target %s://%s matches Wapty's own control plane and is blocked", scheme, authority),
		}
	}

	if g.EnforceScope && s.scope != nil && !s.scope.InScopeStrict(scheme, authority, parsed.URL.Path) {
		return ui.AgentReplayResponse{}, &srpc.WireError{
			Code: http.StatusForbidden,
			Msg:  fmt.Sprintf("target %s://%s%s is out of scope (add an include rule in Target Scope or disable EnforceScope)", scheme, authority, parsed.URL.Path),
		}
	}

	if err := s.checkRateLimit(g.MaxRequestsPerMin); err != nil {
		return ui.AgentReplayResponse{}, err
	}

	var id ui.RoundTripID
	if s.allocID != nil {
		id = s.allocID()
	}

	// If human approval is required for mutating methods, pause in the Intercept queue!
	if g.RequireApprovalForMutating && isMutatingMethod(parsed.Method) && s.inter != nil {
		approved, err := s.inter.WaitForApproval(ctx, id, parsed)
		if err != nil {
			return ui.AgentReplayResponse{}, err
		}
		if !approved {
			return ui.AgentReplayResponse{}, &srpc.WireError{
				Code: http.StatusForbidden,
				Msg:  "agent request was dropped by human operator in Intercept queue",
			}
		}
		// Refresh bodyBytes in case the human edited the request before approving.
		if parsed.Body != nil {
			bodyBytes, _ = io.ReadAll(io.LimitReader(parsed.Body, maxReplayBodyBytes))
			_ = parsed.Body.Close()
			parsed.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		}
	}

	reqDump, _ := httputil.DumpRequest(parsed, true)
	if len(bodyBytes) > 0 {
		parsed.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	} else {
		parsed.Body = http.NoBody
	}

	client := s.newReplayClient(req, g)
	defer client.CloseIdleConnections()

	sentAt := s.now()
	start := time.Now()
	resp, err := client.Do(parsed.WithContext(ctx))
	durationMS := time.Since(start).Milliseconds()
	if err != nil {
		return ui.AgentReplayResponse{}, &srpc.WireError{
			Code: http.StatusBadGateway,
			Msg:  fmt.Sprintf("replay request to %s://%s: %v", scheme, authority, err),
		}
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxReplayBodyBytes))
	if err != nil {
		return ui.AgentReplayResponse{}, fmt.Errorf("read replay response body: %w", err)
	}

	clone := *resp
	clone.TransferEncoding = nil
	clone.Header = resp.Header.Clone()
	clone.Header.Del("Transfer-Encoding")
	clone.Body = io.NopCloser(bytes.NewReader(respBody))
	clone.ContentLength = int64(len(respBody))
	clone.Header.Set("Content-Length", strconv.Itoa(len(respBody)))

	rawRespBytes, err := httputil.DumpResponse(&clone, true)
	if err != nil {
		return ui.AgentReplayResponse{}, fmt.Errorf("dump replay response: %w", err)
	}
	rawResp := string(rawRespBytes)

	agentName := strings.TrimSpace(req.AgentName)
	if agentName == "" {
		agentName = "mcp"
	}
	proxyName := agentName
	if !strings.HasPrefix(proxyName, "agent:") {
		proxyName = "agent:" + proxyName
	}

	if s.rec != nil && id > 0 {
		pq := parsed.URL.Path
		if parsed.URL.RawQuery != "" {
			pq += "?" + parsed.URL.RawQuery
		}
		meta := ui.HistoryMetadataResponse{
			ID:           id,
			Scheme:       scheme,
			Host:         parsed.Host,
			Method:       parsed.Method,
			PathAndQuery: pq,
			StatusCode:   resp.StatusCode,
			ContentType:  resp.Header.Get("Content-Type"),
			StartedAt:    sentAt,
			ProxyName:    proxyName,
		}
		if err := s.rec.RecordExternal(ctx, meta, string(reqDump), rawResp); err != nil {
			return ui.AgentReplayResponse{}, fmt.Errorf("record agent replay in history: %w", err)
		}
	}

	headersText, _, _ := strings.Cut(rawResp, "\r\n\r\n")
	maxBytes := req.MaxResponseBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxResponseBytes
	}
	truncated := false
	bodyOut := string(respBody)
	if len(respBody) > maxBytes {
		bodyOut = string(respBody[:maxBytes])
		truncated = true
	}

	return ui.AgentReplayResponse{
		RoundTripID:     id,
		StatusCode:      resp.StatusCode,
		ContentType:     resp.Header.Get("Content-Type"),
		DurationMS:      durationMS,
		ResponseBytes:   int64(len(respBody)),
		ResponseHeaders: headersText,
		ResponseBody:    bodyOut,
		BodyTruncated:   truncated,
	}, nil
}

// RegisterAPI registers agent guardrail and replay sRPC endpoints on mux.
func (s *Service) RegisterAPI(mux srpc.Mux) {
	ui.AgentGuardrailsGetEP.Register(mux, func(_ context.Context, _ ui.AgentGuardrailsGetRequest) (ui.AgentGuardrails, error) {
		return s.Guardrails(), nil
	})
	ui.AgentGuardrailsSetEP.Register(mux, func(_ context.Context, req ui.AgentGuardrails) (ui.AgentGuardrails, error) {
		return s.SetGuardrails(req), nil
	})
	ui.AgentReplayEP.Register(mux, func(ctx context.Context, req ui.AgentReplayRequest) (ui.AgentReplayResponse, error) {
		return s.Replay(ctx, req)
	})
}
