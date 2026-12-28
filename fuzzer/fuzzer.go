// Package fuzzer implements a lightweight Intruder-style parameterized HTTP fuzzer.
package fuzzer

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"iter"
	"net"
	"net/http"
	"net/http/httputil"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/empijei/srpc"
	"github.com/empijei/web-proxy/scope"
	"github.com/empijei/web-proxy/ui"
)

const (
	defaultConcurrency = 5
	maxConcurrency     = 20
	defaultMaxRPS      = 20
	maxAllowedRPS      = 200
	maxPayloadsPerRun  = 500
	maxFuzzBodyBytes   = 16 * 1024 * 1024
	maxRedirectHops    = 10
	defaultReqTimeout  = 10 * time.Second
	pendingRunTTL      = 2 * time.Minute
	maxPendingRuns     = 64
	runIDByteLen       = 16
)

var markerRegex = regexp.MustCompile(`§[^§]*§`)

var builtinWordlists = map[string][]string{
	"common-paths": {
		"admin", "api", "login", "logout", "health", "metrics", "status",
		"debug", "swagger.json", "openapi.json", "robots.txt", ".env", "config",
	},
	"sqli-basic": {
		"'", `"`, "' OR '1'='1", `" OR "1"="1`, "1' ORDER BY 1--",
		"1 UNION SELECT NULL--", "'; WAITFOR DELAY '0:0:2'--", "-1", "0", "999999",
	},
	"xss-basic": {
		`<script>alert(1)</script>`, `"><img src=x onerror=alert(1)>`,
		`'><svg/onload=alert(1)>`, `javascript:alert(1)`, `{{7*7}}`, `${7*7}`,
	},
	"auth-bypass": {
		"127.0.0.1", "localhost", "0.0.0.0", "admin", "true", "0", "1", "../",
	},
}

type pendingRun struct {
	req       ui.FuzzerRunRequest
	createdAt time.Time
}

// Service runs parameterized fuzzing sweeps with concurrency, rate limits, and scope enforcement.
type Service struct {
	scope *scope.Manager

	mu                 sync.Mutex
	blockedAuthorities []string
	pending            map[string]pendingRun
}

// NewService constructs a fuzzer Service optionally guarded by a scope Manager.
func NewService(sm *scope.Manager) *Service {
	return &Service{
		scope:   sm,
		pending: make(map[string]pendingRun),
	}
}

// SetBlockedAuthorities configures host:port listeners (e.g. Wapty's own UI/proxy) that
// the fuzzer refuses to target.
func (s *Service) SetBlockedAuthorities(addrs ...string) {
	s.mu.Lock()
	s.blockedAuthorities = append([]string(nil), addrs...)
	s.mu.Unlock()
}

func (s *Service) isBlockedAuthority(authority string) bool {
	s.mu.Lock()
	blocked := append([]string(nil), s.blockedAuthorities...)
	s.mu.Unlock()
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

// ResolvePayloads resolves the payload list for req (capped at maxPayloadsPerRun).
func ResolvePayloads(req ui.FuzzerRunRequest) ([]string, error) {
	return resolvePayloads(req)
}

// TemplateMethod extracts the HTTP method from a raw request template.
func TemplateMethod(raw string) string {
	firstLine, _, _ := strings.Cut(strings.TrimSpace(raw), "\n")
	firstLine = strings.TrimRight(firstLine, "\r")
	method, _, _ := strings.Cut(firstLine, " ")
	return strings.ToUpper(strings.TrimSpace(method))
}

// Wordlists returns metadata for all built-in wordlists.
func (s *Service) Wordlists() []ui.FuzzerWordlistInfo {
	names := make([]string, 0, len(builtinWordlists))
	for k := range builtinWordlists {
		names = append(names, k)
	}
	slices.Sort(names)
	out := make([]ui.FuzzerWordlistInfo, len(names))
	for i, name := range names {
		out[i] = ui.FuzzerWordlistInfo{Name: name, Count: len(builtinWordlists[name])}
	}
	return out
}

func resolveNumberRange(start, end int) ([]string, error) {
	if end < start {
		return nil, errors.New("range_end must be >= range_start")
	}
	count := end - start + 1
	if count > maxPayloadsPerRun {
		return nil, fmt.Errorf("number range exceeds max %d payloads", maxPayloadsPerRun)
	}
	out := make([]string, count)
	for i := range count {
		out[i] = strconv.Itoa(start + i)
	}
	return out, nil
}

func resolvePayloads(req ui.FuzzerRunRequest) ([]string, error) {
	if len(req.Payloads) > 0 {
		if len(req.Payloads) > maxPayloadsPerRun {
			return req.Payloads[:maxPayloadsPerRun], nil
		}
		return req.Payloads, nil
	}
	wl := strings.TrimSpace(req.Wordlist)
	if wl == "" {
		return nil, errors.New("provide payloads or a built-in wordlist")
	}
	if wl == "numbers" {
		return resolveNumberRange(req.RangeStart, req.RangeEnd)
	}
	list, ok := builtinWordlists[wl]
	if !ok {
		return nil, fmt.Errorf("unknown built-in wordlist %q", wl)
	}
	return slices.Clone(list), nil
}

func normalizeRawRequest(raw string) []byte {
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

func (s *Service) executeOne(ctx context.Context, client *http.Client, scheme, authority, rendered string, enforceScope bool) ui.FuzzerResult {
	normalized := normalizeRawRequest(rendered)
	parsed, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(normalized)))
	if err != nil {
		return ui.FuzzerResult{Error: fmt.Sprintf("parse request: %v", err)}
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(parsed.Body, maxFuzzBodyBytes))
	_ = parsed.Body.Close()
	if err != nil {
		return ui.FuzzerResult{Error: fmt.Sprintf("read body: %v", err)}
	}

	if s.isBlockedAuthority(authority) {
		return ui.FuzzerResult{Error: fmt.Sprintf("fuzz target %s://%s matches Wapty's own control plane and is blocked", scheme, authority)}
	}
	if enforceScope && s.scope != nil && !s.scope.InScopeStrict(scheme, authority, parsed.URL.Path) {
		return ui.FuzzerResult{Error: fmt.Sprintf("fuzz target %s://%s%s is out of scope", scheme, authority, parsed.URL.Path)}
	}

	parsed.URL.Scheme = scheme
	parsed.URL.Host = authority
	parsed.RequestURI = ""
	if parsed.Host == "" {
		parsed.Host = authority
	}
	if len(bodyBytes) > 0 {
		parsed.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		parsed.ContentLength = int64(len(bodyBytes))
		parsed.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))
	} else {
		parsed.Body = http.NoBody
		parsed.ContentLength = 0
		parsed.Header.Del("Content-Length")
	}
	parsed.TransferEncoding = nil
	parsed.Header.Del("Transfer-Encoding")

	start := time.Now()
	resp, err := client.Do(parsed.WithContext(ctx))
	durMS := time.Since(start).Milliseconds()
	if err != nil {
		return ui.FuzzerResult{DurationMS: durMS, Error: err.Error()}
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxFuzzBodyBytes))
	if err != nil {
		return ui.FuzzerResult{StatusCode: resp.StatusCode, DurationMS: durMS, Error: err.Error()}
	}

	clone := *resp
	clone.TransferEncoding = nil
	clone.Header = resp.Header.Clone()
	clone.Header.Del("Transfer-Encoding")
	clone.Body = io.NopCloser(bytes.NewReader(respBody))
	clone.ContentLength = int64(len(respBody))
	clone.Header.Set("Content-Length", strconv.Itoa(len(respBody)))
	dumped, _ := httputil.DumpResponse(&clone, true)

	return ui.FuzzerResult{
		StatusCode:    resp.StatusCode,
		ResponseBytes: int64(len(respBody)),
		DurationMS:    durMS,
		RawResponse:   string(dumped),
	}
}

func (s *Service) prepareRun(req ui.FuzzerRunRequest) (scheme, authority string, payloads []string, concurrency int, interval time.Duration, err error) {
	if !markerRegex.MatchString(req.RawRequest) {
		return "", "", nil, 0, 0, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  "raw_request must contain at least one §marker§ placeholder",
		}
	}
	scheme = strings.ToLower(strings.TrimSpace(req.Scheme))
	if scheme != "http" && scheme != "https" {
		scheme = "https"
	}
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return "", "", nil, 0, 0, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  "target host is required",
		}
	}
	authority = host
	if req.Port > 0 {
		if h, _, splitErr := net.SplitHostPort(host); splitErr == nil {
			host = h
		}
		authority = net.JoinHostPort(host, strconv.Itoa(req.Port))
	}

	if s.isBlockedAuthority(authority) {
		return "", "", nil, 0, 0, &srpc.WireError{
			Code: http.StatusForbidden,
			Msg:  fmt.Sprintf("fuzz target %s://%s matches Wapty's own control plane and is blocked", scheme, authority),
		}
	}

	samplePath := "/"
	if sampleReq, parseErr := http.ReadRequest(bufio.NewReader(bytes.NewReader(normalizeRawRequest(req.RawRequest)))); parseErr == nil {
		_ = sampleReq.Body.Close()
		if sampleReq.URL != nil && sampleReq.URL.Path != "" {
			samplePath = sampleReq.URL.Path
		}
	}
	if req.EnforceScope && s.scope != nil && !s.scope.InScopeStrict(scheme, authority, samplePath) {
		return "", "", nil, 0, 0, &srpc.WireError{
			Code: http.StatusForbidden,
			Msg:  fmt.Sprintf("fuzz target %s://%s%s is out of scope", scheme, authority, samplePath),
		}
	}

	payloads, err = resolvePayloads(req)
	if err != nil {
		return "", "", nil, 0, 0, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  err.Error(),
		}
	}

	concurrency = req.Concurrency
	if concurrency <= 0 {
		concurrency = defaultConcurrency
	}
	if concurrency > maxConcurrency {
		concurrency = maxConcurrency
	}
	rps := req.MaxRequestsPerSec
	if rps <= 0 {
		rps = defaultMaxRPS
	}
	if rps > maxAllowedRPS {
		rps = maxAllowedRPS
	}
	interval = max(time.Second/time.Duration(rps), time.Millisecond)
	return scheme, authority, payloads, concurrency, interval, nil
}

type fuzzJob struct {
	index   int
	payload string
}

type baselineTracker struct {
	mu     sync.Mutex
	set    bool
	status int
	length int64
}

func (b *baselineTracker) annotate(res *ui.FuzzerResult) {
	if res.Error != "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.set {
		b.set = true
		b.status = res.StatusCode
		b.length = res.ResponseBytes
		return
	}
	res.LengthDelta = res.ResponseBytes - b.length
	res.Interesting = res.StatusCode != b.status || res.LengthDelta != 0
}

func dispatchJobs(ctx context.Context, payloads []string, interval time.Duration, jobs chan<- fuzzJob) {
	defer close(jobs)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for i, payload := range payloads {
		if i > 0 {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
		select {
		case <-ctx.Done():
			return
		case jobs <- fuzzJob{index: i, payload: payload}:
		}
	}
}

// Run executes a fuzzing sweep and streams each FuzzerResult over the returned channel.
func (s *Service) Run(ctx context.Context, req ui.FuzzerRunRequest) (<-chan ui.FuzzerResult, error) {
	scheme, authority, payloads, concurrency, interval, err := s.prepareRun(req)
	if err != nil {
		return nil, err
	}

	client := &http.Client{
		Timeout: defaultReqTimeout,
		Transport: &http.Transport{
			MaxIdleConnsPerHost: concurrency,
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true, //nolint:gosec // Pentesting fuzzer supports self-signed targets.
			},
		},
	}
	if !req.FollowRedirects {
		client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	} else {
		client.CheckRedirect = func(nextReq *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirectHops {
				return errors.New("stopped after 10 redirects")
			}
			if s.isBlockedAuthority(nextReq.URL.Host) {
				return fmt.Errorf("redirect target %s matches Wapty's own control plane and is blocked", nextReq.URL.Host)
			}
			if req.EnforceScope && s.scope != nil && !s.scope.InScopeStrict(nextReq.URL.Scheme, nextReq.URL.Host, nextReq.URL.Path) {
				return fmt.Errorf("redirect target %s is out of scope", nextReq.URL.String())
			}
			return nil
		}
	}

	out := make(chan ui.FuzzerResult, concurrency)
	go func() {
		defer close(out)
		defer client.CloseIdleConnections()

		jobs := make(chan fuzzJob)
		var base baselineTracker
		var wg sync.WaitGroup
		for range min(concurrency, len(payloads)) {
			wg.Go(func() {
				for j := range jobs {
					rendered := markerRegex.ReplaceAllStringFunc(req.RawRequest, func(_ string) string {
						return j.payload
					})
					res := s.executeOne(ctx, client, scheme, authority, rendered, req.EnforceScope)
					res.Index = j.index + 1
					res.Total = len(payloads)
					res.Payload = j.payload
					base.annotate(&res)
					select {
					case <-ctx.Done():
						return
					case out <- res:
					}
				}
			})
		}

		dispatchJobs(ctx, payloads, interval, jobs)
		wg.Wait()
	}()

	return out, nil
}

// RunSync runs a fuzzing sweep to completion and collects all results (used by MCP).
func (s *Service) RunSync(ctx context.Context, req ui.FuzzerRunRequest) ([]ui.FuzzerResult, error) {
	ch, err := s.Run(ctx, req)
	if err != nil {
		return nil, err
	}
	var results []ui.FuzzerResult
	for res := range ch {
		results = append(results, res)
	}
	slices.SortFunc(results, func(a, b ui.FuzzerResult) int {
		return a.Index - b.Index
	})
	return results, nil
}

// Start validates req and stores it under a single-use opaque RunID for streaming via FuzzerRunEP.
func (s *Service) Start(req ui.FuzzerRunRequest) (string, error) {
	if _, _, _, _, _, err := s.prepareRun(req); err != nil {
		return "", err
	}
	var raw [runIDByteLen]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate fuzz run ID: %w", err)
	}
	id := hex.EncodeToString(raw[:])

	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.pending {
		if now.Sub(v.createdAt) > pendingRunTTL {
			delete(s.pending, k)
		}
	}
	if len(s.pending) >= maxPendingRuns {
		return "", &srpc.WireError{
			Code: http.StatusTooManyRequests,
			Msg:  "too many pending fuzzer runs",
		}
	}
	s.pending[id] = pendingRun{req: req, createdAt: now}
	return id, nil
}

func (s *Service) consumeRun(id string) (ui.FuzzerRunRequest, error) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return ui.FuzzerRunRequest{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  "run_id is required (start fuzz run via POST /api/fuzzer/start)",
		}
	}
	s.mu.Lock()
	p, ok := s.pending[trimmed]
	if ok {
		delete(s.pending, trimmed)
	}
	s.mu.Unlock()
	if !ok || time.Since(p.createdAt) > pendingRunTTL {
		return ui.FuzzerRunRequest{}, &srpc.WireError{
			Code: http.StatusNotFound,
			Msg:  "unknown or expired fuzzer run_id",
		}
	}
	return p.req, nil
}

// RegisterAPI registers all Fuzzer sRPC endpoints on mux.
func (s *Service) RegisterAPI(mux srpc.Mux) {
	ui.FuzzerWordlistsEP.Register(mux, func(_ context.Context, _ ui.FuzzerWordlistsRequest) (ui.FuzzerWordlistsResponse, error) {
		return ui.FuzzerWordlistsResponse{Wordlists: s.Wordlists()}, nil
	})

	ui.FuzzerStartEP.Register(mux, func(_ context.Context, req ui.FuzzerRunRequest) (ui.FuzzerStartResponse, error) {
		id, err := s.Start(req)
		if err != nil {
			return ui.FuzzerStartResponse{}, err
		}
		return ui.FuzzerStartResponse{RunID: id}, nil
	})

	ui.FuzzerRunEP.Register(mux, func(ctx context.Context, req ui.FuzzerStreamRequest) (iter.Seq2[ui.FuzzerResult, error], error) {
		runReq, err := s.consumeRun(req.RunID)
		if err != nil {
			return nil, err
		}
		ch, err := s.Run(ctx, runReq)
		if err != nil {
			return nil, err
		}
		return func(yield func(ui.FuzzerResult, error) bool) {
			for res := range ch {
				if !yield(res, nil) {
					return
				}
			}
		}, nil
	})
}
