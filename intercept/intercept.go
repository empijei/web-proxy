// Package intercept implements live HTTP request and response interception middleware.
package intercept

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"iter"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/empijei/srpc"
	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/scope"
	"github.com/empijei/web-proxy/ui"
)

const (
	droppedBodyText   = "Dropped by Wapty intercept\n"
	maxPendingItems   = 200
	maxSSESubscribers = 64
)

type decision struct {
	action            string
	editedRaw         string
	keepContentLength bool
}

type pendingEntry struct {
	item       ui.InterceptPendingItem
	req        *http.Request // used when validating edited responses
	decisionCh chan decision
}

// ScopeChecker reports whether a request target is in scope.
type ScopeChecker func(scheme, host, reqPath string) bool

// Engine pauses matching proxy traffic in flight and exposes controls via sRPC.
type Engine struct {
	scopeCheck ScopeChecker
	closed     chan struct{}
	closeOnce  sync.Once

	mu                 sync.Mutex
	version            uint64
	enabled            bool
	interceptRequests  bool
	interceptResponses bool
	inScopeOnly        bool
	nextItemID         int64
	nextRuleID         int64
	pending            []*pendingEntry
	rules              []ui.BreakpointRule
	nextSubID          uint64
	subs               map[uint64]chan ui.InterceptState
}

// NewEngine constructs a new intercept engine.
// scopeCheck may be nil, in which case all traffic is treated as in scope.
func NewEngine(scopeCheck ScopeChecker) *Engine {
	return &Engine{
		scopeCheck:        scopeCheck,
		closed:            make(chan struct{}),
		interceptRequests: true,
		subs:              make(map[uint64]chan ui.InterceptState),
	}
}

// Stop unblocks all pending intercepted requests by forwarding them unmodified.
func (e *Engine) Stop() {
	e.closeOnce.Do(func() {
		close(e.closed)
		e.ForwardAll()
	})
}

// MiddleWare returns the request and response interceptor middleware for proxy.Proxy.
func (e *Engine) MiddleWare() (proxy.RequestInterceptorMiddleWare, proxy.ResponseInterceptorMiddleWare) {
	return e.onReq, e.onResp
}

// State returns a snapshot of the current interception configuration, pending queue, and rules.
func (e *Engine) State() ui.InterceptState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshotLocked()
}

func (e *Engine) snapshotLocked() ui.InterceptState {
	pending := make([]ui.InterceptPendingItem, len(e.pending))
	for i, p := range e.pending {
		pending[i] = p.item
	}
	rules := make([]ui.BreakpointRule, len(e.rules))
	copy(rules, e.rules)
	return ui.InterceptState{
		Version:            e.version,
		Enabled:            e.enabled,
		InterceptRequests:  e.interceptRequests,
		InterceptResponses: e.interceptResponses,
		InScopeOnly:        e.inScopeOnly,
		Pending:            pending,
		Rules:              rules,
	}
}

func (e *Engine) broadcastLocked() {
	e.version++
	snap := e.snapshotLocked()
	for _, ch := range e.subs {
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- snap:
		default:
		}
	}
}

// SetConfig updates global interception flags. Turning interception off forwards
// all currently queued items unmodified.
func (e *Engine) SetConfig(req ui.InterceptConfigRequest) ui.InterceptState {
	e.mu.Lock()
	wasEnabled := e.enabled
	e.enabled = req.Enabled
	e.interceptRequests = req.InterceptRequests
	e.interceptResponses = req.InterceptResponses
	e.inScopeOnly = req.InScopeOnly
	var toForward []*pendingEntry
	if wasEnabled && !req.Enabled && len(e.pending) > 0 {
		toForward = e.pending
		e.pending = nil
	}
	e.broadcastLocked()
	snap := e.snapshotLocked()
	e.mu.Unlock()

	for _, p := range toForward {
		select {
		case p.decisionCh <- decision{action: ui.InterceptActionForward}:
		default:
		}
	}
	return snap
}

// WaitForApproval enqueues an external (e.g. AI agent) request in the pending
// Intercept queue and blocks until a human operator forwards or drops it, or
// ctx is canceled. If the human edits the request before forwarding, req is
// mutated in place. Returns (true, nil) when approved and (false, nil) when dropped.
func (e *Engine) WaitForApproval(ctx context.Context, rtID ui.RoundTripID, req *http.Request) (bool, error) {
	raw, err := DumpRequestForEdit(req)
	if err != nil {
		return false, fmt.Errorf("dump request for approval: %w", err)
	}
	host := req.Host
	if host == "" {
		host = req.URL.Host
	}
	entry := e.enqueue(ui.InterceptPendingItem{
		RoundTripID:  rtID,
		Phase:        ui.InterceptPhaseRequest,
		Scheme:       req.URL.Scheme,
		Host:         host,
		Method:       req.Method,
		PathAndQuery: pathAndQuery(req),
		Raw:          raw,
		StartedAt:    time.Now(),
	}, req)
	if entry == nil {
		return false, &srpc.WireError{
			Code: http.StatusTooManyRequests,
			Msg:  "intercept approval queue is full",
		}
	}

	var dec decision
	select {
	case dec = <-entry.decisionCh:
	case <-ctx.Done():
		e.removePending(entry.item.ID)
		return false, ctx.Err()
	case <-e.closed:
		e.removePending(entry.item.ID)
		return false, context.Canceled
	}

	if dec.action == ui.InterceptActionDrop {
		return false, nil
	}
	if dec.editedRaw != "" && dec.editedRaw != raw {
		if err := ApplyEditedRequest(req, dec.editedRaw, dec.keepContentLength); err != nil {
			return false, fmt.Errorf("apply approved edits: %w", err)
		}
	}
	return true, nil
}

// ForwardAll forwards every currently queued item unmodified.
func (e *Engine) ForwardAll() int {
	e.mu.Lock()
	toForward := e.pending
	e.pending = nil
	e.broadcastLocked()
	e.mu.Unlock()

	for _, p := range toForward {
		select {
		case p.decisionCh <- decision{action: ui.InterceptActionForward}:
		default:
		}
	}
	return len(toForward)
}

// Resolve forwards or drops a specific pending intercepted item.
func (e *Engine) Resolve(req ui.InterceptResolveRequest) error {
	if req.Action != ui.InterceptActionForward && req.Action != ui.InterceptActionDrop {
		return &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  fmt.Sprintf("unsupported intercept action %q", req.Action),
		}
	}

	e.mu.Lock()
	idx := slices.IndexFunc(e.pending, func(p *pendingEntry) bool {
		return p.item.ID == req.ID
	})
	if idx == -1 {
		e.mu.Unlock()
		return &srpc.WireError{
			Code: http.StatusNotFound,
			Msg:  fmt.Sprintf("pending intercept item %d not found", req.ID),
		}
	}
	entry := e.pending[idx]

	// Validate edited HTTP before removing the item from the pending queue so the
	// user can fix syntax errors without losing the paused request/response.
	if req.Action == ui.InterceptActionForward && req.EditedRaw != "" && req.EditedRaw != entry.item.Raw {
		var err error
		if entry.item.Phase == ui.InterceptPhaseRequest {
			_, _, err = parseEditedRequest(req.EditedRaw, req.KeepContentLength)
		} else {
			_, err = parseEditedResponse(req.EditedRaw, entry.req, req.KeepContentLength)
		}
		if err != nil {
			e.mu.Unlock()
			return &srpc.WireError{
				Code: http.StatusBadRequest,
				Msg:  err.Error(),
			}
		}
	}

	e.pending = slices.Delete(e.pending, idx, idx+1)
	e.broadcastLocked()
	e.mu.Unlock()

	select {
	case entry.decisionCh <- decision{
		action:            req.Action,
		editedRaw:         req.EditedRaw,
		keepContentLength: req.KeepContentLength,
	}:
	default:
	}
	return nil
}

// AddRule validates and adds a conditional breakpoint rule.
func (e *Engine) AddRule(req ui.InterceptRuleAddRequest) (ui.InterceptState, error) {
	phase := strings.ToLower(strings.TrimSpace(req.Phase))
	if phase == "" {
		phase = ui.InterceptPhaseRequest
	}
	if phase != ui.InterceptPhaseRequest && phase != ui.InterceptPhaseResponse && phase != ui.InterceptPhaseBoth {
		return ui.InterceptState{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  fmt.Sprintf("invalid breakpoint phase %q", req.Phase),
		}
	}
	hostPattern := strings.TrimSpace(req.HostPattern)
	if err := scope.ValidateHostPattern(hostPattern); err != nil {
		return ui.InterceptState{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  err.Error(),
		}
	}

	e.mu.Lock()
	e.nextRuleID++
	e.rules = append(e.rules, ui.BreakpointRule{
		ID:          e.nextRuleID,
		Enabled:     true,
		Phase:       phase,
		InScopeOnly: req.InScopeOnly,
		Method:      strings.ToUpper(strings.TrimSpace(req.Method)),
		HostPattern: hostPattern,
		PathPrefix:  strings.TrimSpace(req.PathPrefix),
		ContentType: strings.TrimSpace(req.ContentType),
	})
	e.broadcastLocked()
	snap := e.snapshotLocked()
	e.mu.Unlock()
	return snap, nil
}

// DeleteRule deletes a conditional breakpoint rule by ID.
func (e *Engine) DeleteRule(id int64) ui.InterceptState {
	e.mu.Lock()
	e.rules = slices.DeleteFunc(e.rules, func(r ui.BreakpointRule) bool {
		return r.ID == id
	})
	e.broadcastLocked()
	snap := e.snapshotLocked()
	e.mu.Unlock()
	return snap
}

// ToggleRule enables or disables a conditional breakpoint rule by ID.
func (e *Engine) ToggleRule(id int64, enabled bool) ui.InterceptState {
	e.mu.Lock()
	for i := range e.rules {
		if e.rules[i].ID == id {
			e.rules[i].Enabled = enabled
			break
		}
	}
	e.broadcastLocked()
	snap := e.snapshotLocked()
	e.mu.Unlock()
	return snap
}

func (e *Engine) isInScope(scheme, host, reqPath string) bool {
	if e.scopeCheck == nil {
		return true
	}
	return e.scopeCheck(scheme, host, reqPath)
}

func (e *Engine) shouldIntercept(phase, scheme, host, reqPath, method, contentType string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return false
	}

	hasEnabledRules := false
	for _, r := range e.rules {
		if !r.Enabled {
			continue
		}
		hasEnabledRules = true
		if r.Phase != ui.InterceptPhaseBoth && r.Phase != phase {
			continue
		}
		if r.InScopeOnly && !e.isInScope(scheme, host, reqPath) {
			continue
		}
		if r.Method != "" && !strings.EqualFold(r.Method, method) {
			continue
		}
		if !scope.MatchHost(r.HostPattern, host) {
			continue
		}
		if r.PathPrefix != "" && !strings.HasPrefix(reqPath, r.PathPrefix) {
			continue
		}
		if r.ContentType != "" && !strings.Contains(strings.ToLower(contentType), strings.ToLower(r.ContentType)) {
			continue
		}
		return true
	}
	if hasEnabledRules {
		return false
	}

	if phase == ui.InterceptPhaseRequest && !e.interceptRequests {
		return false
	}
	if phase == ui.InterceptPhaseResponse && !e.interceptResponses {
		return false
	}
	if e.inScopeOnly && !e.isInScope(scheme, host, reqPath) {
		return false
	}
	return true
}

func (e *Engine) enqueue(item ui.InterceptPendingItem, req *http.Request) *pendingEntry {
	e.mu.Lock()
	if len(e.pending) >= maxPendingItems {
		e.mu.Unlock()
		return nil
	}
	e.nextItemID++
	item.ID = e.nextItemID
	entry := &pendingEntry{
		item:       item,
		req:        req,
		decisionCh: make(chan decision, 1),
	}
	e.pending = append(e.pending, entry)
	e.broadcastLocked()
	e.mu.Unlock()
	return entry
}

func (e *Engine) removePending(id int64) {
	e.mu.Lock()
	before := len(e.pending)
	e.pending = slices.DeleteFunc(e.pending, func(p *pendingEntry) bool {
		return p.item.ID == id
	})
	if len(e.pending) != before {
		e.broadcastLocked()
	}
	e.mu.Unlock()
}

func droppedResponse(req *http.Request) *http.Response {
	h := make(http.Header)
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("X-Wapty-Dropped", "true")
	h.Set("Content-Length", strconv.Itoa(len(droppedBodyText)))
	return &http.Response{
		StatusCode:    http.StatusBadGateway,
		Status:        "502 Bad Gateway",
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        h,
		Body:          io.NopCloser(strings.NewReader(droppedBodyText)),
		ContentLength: int64(len(droppedBodyText)),
		Request:       req,
	}
}

func pathAndQuery(req *http.Request) string {
	if req == nil || req.URL == nil {
		return ""
	}
	if req.URL.RawQuery == "" {
		return req.URL.Path
	}
	return req.URL.Path + "?" + req.URL.RawQuery
}

func (e *Engine) onReq(next proxy.RequestInterceptor) proxy.RequestInterceptor {
	return func(rt *proxy.RoundTrip, req *http.Request) *http.Response {
		scheme := req.URL.Scheme
		host := req.URL.Host
		if host == "" {
			host = req.Host
		}
		if !e.shouldIntercept(ui.InterceptPhaseRequest, scheme, host, req.URL.Path, req.Method, req.Header.Get("Content-Type")) {
			return next(rt, req)
		}

		raw, err := DumpRequestForEdit(req)
		if err != nil {
			l.Errorf("Cannot dump request for intercept: %v", err)
			return next(rt, req)
		}

		entry := e.enqueue(ui.InterceptPendingItem{
			RoundTripID:  rt.ID,
			Phase:        ui.InterceptPhaseRequest,
			Scheme:       scheme,
			Host:         host,
			Method:       req.Method,
			PathAndQuery: pathAndQuery(req),
			Raw:          raw,
			StartedAt:    time.Now(),
		}, req)
		if entry == nil {
			l.Warnf("Intercept queue full (%d pending); forwarding request #%d unmodified", maxPendingItems, rt.ID)
			return next(rt, req)
		}

		var dec decision
		select {
		case dec = <-entry.decisionCh:
		case <-req.Context().Done():
			e.removePending(entry.item.ID)
			return droppedResponse(req)
		case <-e.closed:
			e.removePending(entry.item.ID)
			return next(rt, req)
		}

		if dec.action == ui.InterceptActionDrop {
			return droppedResponse(req)
		}
		if dec.editedRaw != "" && dec.editedRaw != raw {
			if err := ApplyEditedRequest(req, dec.editedRaw, dec.keepContentLength); err != nil {
				l.Errorf("Cannot apply edited request for roundtrip %d: %v", rt.ID, err)
			} else {
				rt.RequestEdited = true
			}
		}
		return next(rt, req)
	}
}

func (e *Engine) onResp(next proxy.ResponseInterceptor) proxy.ResponseInterceptor {
	return func(rt *proxy.RoundTrip, resp *http.Response) {
		if rt.Skipped {
			next(rt, resp)
			return
		}
		var scheme, host, reqPath, method, pq string
		ctx := context.Background()
		if resp.Request != nil {
			ctx = resp.Request.Context()
			scheme = resp.Request.URL.Scheme
			host = resp.Request.URL.Host
			if host == "" {
				host = resp.Request.Host
			}
			reqPath = resp.Request.URL.Path
			method = resp.Request.Method
			pq = pathAndQuery(resp.Request)
		}

		if !e.shouldIntercept(ui.InterceptPhaseResponse, scheme, host, reqPath, method, resp.Header.Get("Content-Type")) {
			next(rt, resp)
			return
		}

		raw, err := DumpResponseForEdit(resp)
		if err != nil {
			l.Errorf("Cannot dump response for intercept: %v", err)
			next(rt, resp)
			return
		}

		entry := e.enqueue(ui.InterceptPendingItem{
			RoundTripID:  rt.ID,
			Phase:        ui.InterceptPhaseResponse,
			Scheme:       scheme,
			Host:         host,
			Method:       method,
			PathAndQuery: pq,
			StatusCode:   resp.StatusCode,
			Raw:          raw,
			StartedAt:    time.Now(),
		}, resp.Request)
		if entry == nil {
			l.Warnf("Intercept queue full (%d pending); forwarding response #%d unmodified", maxPendingItems, rt.ID)
			next(rt, resp)
			return
		}

		var dec decision
		select {
		case dec = <-entry.decisionCh:
		case <-ctx.Done():
			e.removePending(entry.item.ID)
			next(rt, resp)
			return
		case <-e.closed:
			e.removePending(entry.item.ID)
			next(rt, resp)
			return
		}

		if dec.action == ui.InterceptActionDrop {
			resp.StatusCode = http.StatusBadGateway
			resp.Status = "502 Bad Gateway"
			resp.Header = make(http.Header)
			resp.Header.Set("Content-Type", "text/plain; charset=utf-8")
			resp.Header.Set("X-Wapty-Dropped", "true")
			resp.Header.Set("Content-Length", strconv.Itoa(len(droppedBodyText)))
			resp.TransferEncoding = nil
			resp.Body = io.NopCloser(bytes.NewReader([]byte(droppedBodyText)))
			resp.ContentLength = int64(len(droppedBodyText))
			rt.ResponseEdited = true
			next(rt, resp)
			return
		}

		if dec.editedRaw != "" && dec.editedRaw != raw {
			if err := ApplyEditedResponse(resp, dec.editedRaw, dec.keepContentLength); err != nil {
				l.Errorf("Cannot apply edited response for roundtrip %d: %v", rt.ID, err)
			} else {
				rt.ResponseEdited = true
			}
		}
		next(rt, resp)
	}
}

// RegisterAPI registers all live interception endpoints on mux.
func (e *Engine) RegisterAPI(mux srpc.Mux) {
	ui.InterceptEventsEP.Register(mux, func(ctx context.Context, _ ui.InterceptEventsRequest) (iter.Seq2[ui.InterceptState, error], error) {
		ch := make(chan ui.InterceptState, 1)
		e.mu.Lock()
		if len(e.subs) >= maxSSESubscribers {
			e.mu.Unlock()
			return nil, &srpc.WireError{
				Code: http.StatusTooManyRequests,
				Msg:  "too many concurrent intercept SSE subscribers",
			}
		}
		e.nextSubID++
		subID := e.nextSubID
		e.subs[subID] = ch
		ch <- e.snapshotLocked()
		e.mu.Unlock()

		return func(yield func(ui.InterceptState, error) bool) {
			defer func() {
				e.mu.Lock()
				delete(e.subs, subID)
				e.mu.Unlock()
			}()
			for {
				select {
				case <-ctx.Done():
					return
				case <-e.closed:
					return
				case snap := <-ch:
					if !yield(snap, nil) {
						return
					}
				}
			}
		}, nil
	})

	ui.InterceptStateEP.Register(mux, func(_ context.Context, _ ui.InterceptStateRequest) (ui.InterceptState, error) {
		return e.State(), nil
	})

	ui.InterceptConfigEP.Register(mux, func(_ context.Context, req ui.InterceptConfigRequest) (ui.InterceptState, error) {
		return e.SetConfig(req), nil
	})

	ui.InterceptResolveEP.Register(mux, func(_ context.Context, req ui.InterceptResolveRequest) (ui.InterceptResolveResponse, error) {
		if err := e.Resolve(req); err != nil {
			return ui.InterceptResolveResponse{}, err
		}
		return ui.InterceptResolveResponse{}, nil
	})

	ui.InterceptForwardAllEP.Register(mux, func(_ context.Context, _ ui.InterceptForwardAllRequest) (ui.InterceptForwardAllResponse, error) {
		return ui.InterceptForwardAllResponse{Forwarded: e.ForwardAll()}, nil
	})

	ui.InterceptRuleAddEP.Register(mux, func(_ context.Context, req ui.InterceptRuleAddRequest) (ui.InterceptState, error) {
		return e.AddRule(req)
	})

	ui.InterceptRuleDeleteEP.Register(mux, func(_ context.Context, req ui.InterceptRuleDeleteRequest) (ui.InterceptState, error) {
		return e.DeleteRule(req.ID), nil
	})

	ui.InterceptRuleToggleEP.Register(mux, func(_ context.Context, req ui.InterceptRuleToggleRequest) (ui.InterceptState, error) {
		return e.ToggleRule(req.ID, req.Enabled), nil
	})
}
