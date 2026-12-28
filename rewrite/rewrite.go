// Package rewrite implements ordered Match & Replace middleware for proxy requests and responses.
package rewrite

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/empijei/srpc"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/rewrite/internal/rewritedb"
	"github.com/empijei/web-proxy/ui"
)

type compiledRule struct {
	rule  ui.RewriteRule
	regex *regexp.Regexp
}

// Engine stores ordered Match & Replace rules in SQLite and applies them as proxy middleware.
type Engine struct {
	queries *rewritedb.Queries

	mu    sync.RWMutex
	rules []compiledRule
}

// NewEngine initializes the rewrite SQLite schema on db and loads existing rules.
func NewEngine(ctx context.Context, db *sql.DB) (*Engine, error) {
	if _, err := db.ExecContext(ctx, rewritedb.Schema); err != nil {
		return nil, fmt.Errorf("init rewrite schema: %w", err)
	}
	e := &Engine{queries: rewritedb.New(db)}
	if err := e.reload(ctx); err != nil {
		return nil, err
	}
	return e, nil
}

func compileRewrite(r ui.RewriteRule) (compiledRule, error) {
	if !r.IsRegex || r.MatchPattern == "" {
		return compiledRule{rule: r}, nil
	}
	re, err := regexp.Compile(r.MatchPattern)
	if err != nil {
		return compiledRule{}, fmt.Errorf("invalid regex %q: %w", r.MatchPattern, err)
	}
	return compiledRule{rule: r, regex: re}, nil
}

func (e *Engine) reload(ctx context.Context) error {
	rows, err := e.queries.ListRewriteRules(ctx)
	if err != nil {
		return fmt.Errorf("list rewrite rules: %w", err)
	}
	compiled := make([]compiledRule, 0, len(rows))
	for _, row := range rows {
		r := ui.RewriteRule{
			ID:           row.ID,
			Enabled:      row.Enabled,
			Phase:        row.Phase,
			Target:       row.Target,
			IsRegex:      row.IsRegex,
			MatchPattern: row.MatchPattern,
			Replacement:  row.Replacement,
			Comment:      row.Comment,
		}
		cr, err := compileRewrite(r)
		if err != nil {
			continue
		}
		compiled = append(compiled, cr)
	}
	e.mu.Lock()
	e.rules = compiled
	e.mu.Unlock()
	return nil
}

// List returns all configured Match & Replace rules in application order.
func (e *Engine) List() []ui.RewriteRule {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]ui.RewriteRule, len(e.rules))
	for i, cr := range e.rules {
		out[i] = cr.rule
	}
	return out
}

// Add validates and persists a new Match & Replace rule.
func (e *Engine) Add(ctx context.Context, req ui.RewriteAddRequest) (ui.RewriteRule, error) {
	phase := strings.ToLower(strings.TrimSpace(req.Phase))
	if phase == "" {
		phase = ui.InterceptPhaseRequest
	}
	if phase != ui.InterceptPhaseRequest && phase != ui.InterceptPhaseResponse {
		return ui.RewriteRule{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  fmt.Sprintf("invalid rewrite phase %q (want request or response)", req.Phase),
		}
	}
	target := strings.ToLower(strings.TrimSpace(req.Target))
	if target == "" {
		target = ui.RewriteTargetHeader
	}
	if target != ui.RewriteTargetHeader && target != ui.RewriteTargetBody {
		return ui.RewriteRule{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  fmt.Sprintf("invalid rewrite target %q (want header or body)", req.Target),
		}
	}
	if req.MatchPattern == "" && req.Replacement == "" {
		return ui.RewriteRule{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  "match_pattern or replacement is required",
		}
	}
	if _, err := compileRewrite(ui.RewriteRule{IsRegex: req.IsRegex, MatchPattern: req.MatchPattern}); err != nil {
		return ui.RewriteRule{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  err.Error(),
		}
	}

	row, err := e.queries.InsertRewriteRule(ctx, rewritedb.InsertRewriteRuleParams{
		Enabled:      true,
		Phase:        phase,
		Target:       target,
		IsRegex:      req.IsRegex,
		MatchPattern: req.MatchPattern,
		Replacement:  req.Replacement,
		Comment:      strings.TrimSpace(req.Comment),
	})
	if err != nil {
		return ui.RewriteRule{}, fmt.Errorf("insert rewrite rule: %w", err)
	}
	if err := e.reload(ctx); err != nil {
		return ui.RewriteRule{}, err
	}
	return ui.RewriteRule{
		ID:           row.ID,
		Enabled:      row.Enabled,
		Phase:        row.Phase,
		Target:       row.Target,
		IsRegex:      row.IsRegex,
		MatchPattern: row.MatchPattern,
		Replacement:  row.Replacement,
		Comment:      row.Comment,
	}, nil
}

// Toggle enables or disables a rewrite rule by ID.
func (e *Engine) Toggle(ctx context.Context, id int64, enabled bool) error {
	if err := e.queries.SetRewriteRuleEnabled(ctx, rewritedb.SetRewriteRuleEnabledParams{
		Enabled: enabled,
		ID:      id,
	}); err != nil {
		return fmt.Errorf("toggle rewrite rule %d: %w", id, err)
	}
	return e.reload(ctx)
}

// Delete removes a rewrite rule by ID.
func (e *Engine) Delete(ctx context.Context, id int64) error {
	if err := e.queries.DeleteRewriteRule(ctx, id); err != nil {
		return fmt.Errorf("delete rewrite rule %d: %w", id, err)
	}
	return e.reload(ctx)
}

func (e *Engine) activeRules(phase string) []compiledRule {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var out []compiledRule
	for _, cr := range e.rules {
		if cr.rule.Enabled && cr.rule.Phase == phase {
			out = append(out, cr)
		}
	}
	return out
}

func matchHeaderLine(line string, cr compiledRule) (rewritten string, matched bool) {
	if cr.regex != nil {
		if !cr.regex.MatchString(line) {
			return "", false
		}
		return cr.regex.ReplaceAllString(line, cr.rule.Replacement), true
	}
	if !strings.Contains(strings.ToLower(line), strings.ToLower(cr.rule.MatchPattern)) {
		return "", false
	}
	if cr.rule.Replacement == "" {
		return "", true
	}
	rewritten = strings.ReplaceAll(line, cr.rule.MatchPattern, cr.rule.Replacement)
	if rewritten == line {
		rewritten = cr.rule.Replacement
	}
	return rewritten, true
}

func applyHeaderRule(h http.Header, cr compiledRule) bool {
	if cr.rule.MatchPattern == "" {
		k, v, ok := strings.Cut(cr.rule.Replacement, ":")
		if !ok {
			return false
		}
		h.Set(strings.TrimSpace(k), strings.TrimSpace(v))
		return true
	}

	changed := false
	next := make(http.Header, len(h))
	for name, vals := range h {
		for _, val := range vals {
			line := name + ": " + val
			rewritten, matched := matchHeaderLine(line, cr)
			if !matched {
				next.Add(name, val)
				continue
			}
			changed = true
			if strings.TrimSpace(cr.rule.Replacement) == "" {
				continue // Strip matched header.
			}
			if newK, newV, ok := strings.Cut(rewritten, ":"); ok {
				next.Add(strings.TrimSpace(newK), strings.TrimSpace(newV))
			}
		}
	}
	if changed {
		clear(h)
		for k, vals := range next {
			h[k] = vals
		}
	}
	return changed
}

func applyBodyRule(body string, cr compiledRule) (string, bool) {
	if cr.rule.MatchPattern == "" {
		return body, false
	}
	if cr.regex != nil {
		out := cr.regex.ReplaceAllString(body, cr.rule.Replacement)
		return out, out != body
	}
	out := strings.ReplaceAll(body, cr.rule.MatchPattern, cr.rule.Replacement)
	return out, out != body
}

// MiddleWare returns the request and response Match & Replace middleware for proxy.Proxy.
func (e *Engine) MiddleWare() (proxy.RequestInterceptorMiddleWare, proxy.ResponseInterceptorMiddleWare) {
	return e.onReq, e.onResp
}

const maxRewriteBodyBytes = 16 * 1024 * 1024

type stitchedReadCloser struct {
	io.Reader
	io.Closer
}

func rewriteBodyStream(body io.ReadCloser, rules []compiledRule) (newBody io.ReadCloser, newLen int64, changed bool) {
	rawBytes, err := io.ReadAll(io.LimitReader(body, maxRewriteBodyBytes+1))
	if err != nil {
		return stitchedReadCloser{Reader: io.MultiReader(bytes.NewReader(rawBytes), body), Closer: body}, -1, false
	}
	if int64(len(rawBytes)) > maxRewriteBodyBytes {
		// Stream exceeds rewrite buffer cap; pass through unmodified without OOM.
		return stitchedReadCloser{Reader: io.MultiReader(bytes.NewReader(rawBytes), body), Closer: body}, -1, false
	}
	_ = body.Close()
	text := string(rawBytes)
	for _, cr := range rules {
		if updated, ok := applyBodyRule(text, cr); ok {
			text = updated
			changed = true
		}
	}
	newBytes := []byte(text)
	return io.NopCloser(bytes.NewReader(newBytes)), int64(len(newBytes)), changed
}

func (e *Engine) onReq(next proxy.RequestInterceptor) proxy.RequestInterceptor {
	return func(rt *proxy.RoundTrip, req *http.Request) *http.Response {
		rules := e.activeRules(ui.InterceptPhaseRequest)
		if len(rules) == 0 {
			return next(rt, req)
		}

		var bodyRules []compiledRule
		for _, cr := range rules {
			if cr.rule.Target == ui.RewriteTargetHeader {
				if applyHeaderRule(req.Header, cr) {
					rt.RequestEdited = true
				}
			} else {
				bodyRules = append(bodyRules, cr)
			}
		}

		if len(bodyRules) > 0 && req.Body != nil {
			newBody, newLen, changed := rewriteBodyStream(req.Body, bodyRules)
			req.Body = newBody
			if changed {
				rt.RequestEdited = true
				req.ContentLength = newLen
				req.Header.Set("Content-Length", strconv.FormatInt(newLen, 10))
				req.TransferEncoding = nil
				req.Header.Del("Transfer-Encoding")
			}
		}
		return next(rt, req)
	}
}

func (e *Engine) onResp(next proxy.ResponseInterceptor) proxy.ResponseInterceptor {
	return func(rt *proxy.RoundTrip, resp *http.Response) {
		rules := e.activeRules(ui.InterceptPhaseResponse)
		if len(rules) == 0 || rt.Skipped {
			next(rt, resp)
			return
		}

		var bodyRules []compiledRule
		for _, cr := range rules {
			if cr.rule.Target == ui.RewriteTargetHeader {
				if applyHeaderRule(resp.Header, cr) {
					rt.ResponseEdited = true
				}
			} else {
				bodyRules = append(bodyRules, cr)
			}
		}

		if len(bodyRules) > 0 && resp.Body != nil {
			newBody, newLen, changed := rewriteBodyStream(resp.Body, bodyRules)
			resp.Body = newBody
			if changed {
				rt.ResponseEdited = true
				resp.ContentLength = newLen
				resp.Header.Set("Content-Length", strconv.FormatInt(newLen, 10))
				resp.TransferEncoding = nil
				resp.Header.Del("Transfer-Encoding")
			}
		}
		next(rt, resp)
	}
}

// RegisterAPI registers all Match & Replace sRPC endpoints on mux.
func (e *Engine) RegisterAPI(mux srpc.Mux) {
	ui.RewriteListEP.Register(mux, func(_ context.Context, _ ui.RewriteListRequest) (ui.RewriteListResponse, error) {
		return ui.RewriteListResponse{Rules: e.List()}, nil
	})
	ui.RewriteAddEP.Register(mux, func(ctx context.Context, req ui.RewriteAddRequest) (ui.RewriteAddResponse, error) {
		rule, err := e.Add(ctx, req)
		if err != nil {
			return ui.RewriteAddResponse{}, err
		}
		return ui.RewriteAddResponse{Rule: rule}, nil
	})
	ui.RewriteToggleEP.Register(mux, func(ctx context.Context, req ui.RewriteToggleRequest) (ui.RewriteToggleResponse, error) {
		if err := e.Toggle(ctx, req.ID, req.Enabled); err != nil {
			return ui.RewriteToggleResponse{}, err
		}
		return ui.RewriteToggleResponse{}, nil
	})
	ui.RewriteDeleteEP.Register(mux, func(ctx context.Context, req ui.RewriteDeleteRequest) (ui.RewriteDeleteResponse, error) {
		if err := e.Delete(ctx, req.ID); err != nil {
			return ui.RewriteDeleteResponse{}, err
		}
		return ui.RewriteDeleteResponse{}, nil
	})
}
