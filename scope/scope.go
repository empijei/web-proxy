// Package scope manages target include/exclude scope rules backed by SQLite.
package scope

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/empijei/srpc"
	"github.com/empijei/web-proxy/scope/internal/scopedb"
	"github.com/empijei/web-proxy/ui"
)

type compiledRule struct {
	rule  ui.ScopeRule
	regex *regexp.Regexp
}

// Manager stores and evaluates target scope rules.
type Manager struct {
	queries *scopedb.Queries

	mu    sync.RWMutex
	rules []compiledRule

	recordInScopeOnly atomic.Bool
	skipStaticAssets  atomic.Bool
}

// NewManager initializes the scope schema on db and loads existing rules.
func NewManager(ctx context.Context, db *sql.DB) (*Manager, error) {
	if _, err := db.ExecContext(ctx, scopedb.Schema); err != nil {
		return nil, fmt.Errorf("init scope schema: %w", err)
	}
	m := &Manager{
		queries: scopedb.New(db),
	}
	m.skipStaticAssets.Store(true)
	if err := m.reload(ctx); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) reload(ctx context.Context) error {
	rows, err := m.queries.ListScopeRules(ctx)
	if err != nil {
		return fmt.Errorf("list scope rules: %w", err)
	}
	compiled := make([]compiledRule, 0, len(rows))
	for _, row := range rows {
		r := ui.ScopeRule{
			ID:          row.ID,
			Enabled:     row.Enabled,
			Exclude:     row.Exclude,
			Scheme:      row.Scheme,
			HostPattern: row.HostPattern,
			PathPrefix:  row.PathPrefix,
		}
		cr, err := compileRule(r)
		if err != nil {
			continue
		}
		compiled = append(compiled, cr)
	}
	m.mu.Lock()
	m.rules = compiled
	m.mu.Unlock()
	return nil
}

func compileRule(r ui.ScopeRule) (compiledRule, error) {
	p := strings.TrimSpace(r.HostPattern)
	if p == "" {
		return compiledRule{rule: r}, nil
	}
	re, err := compileHostPattern(p)
	if err != nil {
		return compiledRule{}, err
	}
	return compiledRule{rule: r, regex: re}, nil
}

// compileHostPattern validates and compiles a non-empty host pattern.
// Patterns prefixed with "re:" are compiled as Go regular expressions; otherwise
// they are treated as case-insensitive globs where "*" matches any substring.
func compileHostPattern(p string) (*regexp.Regexp, error) {
	if expr, ok := strings.CutPrefix(p, "re:"); ok {
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, fmt.Errorf("invalid host regex %q: %w", expr, err)
		}
		return re, nil
	}
	escaped := regexp.QuoteMeta(strings.ToLower(p))
	globExpr := "^" + strings.ReplaceAll(escaped, `\*`, `.*`) + "$"
	re, err := regexp.Compile(globExpr)
	if err != nil {
		return nil, fmt.Errorf("invalid host pattern %q: %w", p, err)
	}
	return re, nil
}

// ValidateHostPattern checks whether pattern is a valid host pattern.
func ValidateHostPattern(pattern string) error {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return nil
	}
	_, err := compileHostPattern(p)
	return err
}

// MatchHost returns true if host matches pattern.
// Empty pattern matches any host. Unless pattern contains ":" or starts with "re:",
// any port suffix on host is stripped before matching.
func MatchHost(pattern, host string) bool {
	p := strings.TrimSpace(pattern)
	if p == "" {
		return true
	}
	re, err := compileHostPattern(p)
	if err != nil {
		return false
	}
	return matchCompiledHost(p, re, host)
}

func matchCompiledHost(pattern string, re *regexp.Regexp, host string) bool {
	if re == nil {
		return true
	}
	if strings.HasPrefix(pattern, "re:") {
		return re.MatchString(host)
	}
	candidate := strings.ToLower(host)
	if !strings.Contains(pattern, ":") {
		if h, _, err := net.SplitHostPort(candidate); err == nil {
			candidate = h
		}
	}
	return re.MatchString(candidate)
}

func (cr compiledRule) matches(scheme, host, reqPath string) bool {
	if cr.rule.Scheme != "" && !strings.EqualFold(cr.rule.Scheme, scheme) {
		return false
	}
	if !matchCompiledHost(cr.rule.HostPattern, cr.regex, host) {
		return false
	}
	if cr.rule.PathPrefix != "" && !strings.HasPrefix(reqPath, cr.rule.PathPrefix) {
		return false
	}
	return true
}

// InScope reports whether the target (scheme, host, reqPath) is in scope.
//
// When no enabled include rules exist, everything not matching an enabled
// exclude rule is considered in scope. When at least one enabled include rule
// exists, the target must match an include rule and no exclude rule.
func (m *Manager) InScope(scheme, host, reqPath string) bool {
	return m.evalScope(scheme, host, reqPath, false)
}

// InScopeStrict reports whether (scheme, host, reqPath) is explicitly in scope.
// Unlike InScope, it fails closed (returns false) when no enabled include rules exist,
// making it suitable for guarding autonomous AI agent active requests.
func (m *Manager) InScopeStrict(scheme, host, reqPath string) bool {
	return m.evalScope(scheme, host, reqPath, true)
}

func (m *Manager) evalScope(scheme, host, reqPath string, requireInclude bool) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	hasInclude := false
	matchedInclude := false
	for _, cr := range m.rules {
		if !cr.rule.Enabled {
			continue
		}
		if cr.rule.Exclude {
			if cr.matches(scheme, host, reqPath) {
				return false
			}
			continue
		}
		hasInclude = true
		if !matchedInclude && cr.matches(scheme, host, reqPath) {
			matchedInclude = true
		}
	}
	if !hasInclude {
		return !requireInclude
	}
	return matchedInclude
}

// List returns all configured scope rules.
func (m *Manager) List() []ui.ScopeRule {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ui.ScopeRule, len(m.rules))
	for i, cr := range m.rules {
		out[i] = cr.rule
	}
	return out
}

// Add validates and persists a new scope rule.
func (m *Manager) Add(ctx context.Context, req ui.ScopeAddRequest) (ui.ScopeRule, error) {
	scheme := strings.ToLower(strings.TrimSpace(req.Scheme))
	hostPattern := strings.TrimSpace(req.HostPattern)
	pathPrefix := strings.TrimSpace(req.PathPrefix)
	if err := ValidateHostPattern(hostPattern); err != nil {
		return ui.ScopeRule{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  err.Error(),
		}
	}
	row, err := m.queries.InsertScopeRule(ctx, scopedb.InsertScopeRuleParams{
		Enabled:     true,
		Exclude:     req.Exclude,
		Scheme:      scheme,
		HostPattern: hostPattern,
		PathPrefix:  pathPrefix,
	})
	if err != nil {
		return ui.ScopeRule{}, fmt.Errorf("insert scope rule: %w", err)
	}
	if err := m.reload(ctx); err != nil {
		return ui.ScopeRule{}, err
	}
	return ui.ScopeRule{
		ID:          row.ID,
		Enabled:     row.Enabled,
		Exclude:     row.Exclude,
		Scheme:      row.Scheme,
		HostPattern: row.HostPattern,
		PathPrefix:  row.PathPrefix,
	}, nil
}

// Delete removes a scope rule by ID.
func (m *Manager) Delete(ctx context.Context, id int64) error {
	if err := m.queries.DeleteScopeRule(ctx, id); err != nil {
		return fmt.Errorf("delete scope rule %d: %w", id, err)
	}
	return m.reload(ctx)
}

// Toggle enables or disables a scope rule by ID.
func (m *Manager) Toggle(ctx context.Context, id int64, enabled bool) error {
	if err := m.queries.SetScopeRuleEnabled(ctx, scopedb.SetScopeRuleEnabledParams{
		Enabled: enabled,
		ID:      id,
	}); err != nil {
		return fmt.Errorf("toggle scope rule %d: %w", id, err)
	}
	return m.reload(ctx)
}

// RecordInScopeOnly reports whether out-of-scope traffic should skip history recording.
func (m *Manager) RecordInScopeOnly() bool {
	return m.recordInScopeOnly.Load()
}

// SetRecordInScopeOnly configures whether out-of-scope traffic skips history recording.
func (m *Manager) SetRecordInScopeOnly(v bool) {
	m.recordInScopeOnly.Store(v)
}

// SkipStaticAssets reports whether non-security static media/CSS assets skip history recording.
func (m *Manager) SkipStaticAssets() bool {
	return m.skipStaticAssets.Load()
}

// SetSkipStaticAssets configures whether non-security static media/CSS assets skip history recording.
func (m *Manager) SetSkipStaticAssets(v bool) {
	m.skipStaticAssets.Store(v)
}

// RegisterAPI registers all target scope endpoints on mux.
func (m *Manager) RegisterAPI(mux srpc.Mux) {
	ui.ScopeListEP.Register(mux, func(_ context.Context, _ ui.ScopeListRequest) (ui.ScopeListResponse, error) {
		return ui.ScopeListResponse{
			Rules:             m.List(),
			RecordInScopeOnly: m.RecordInScopeOnly(),
			SkipStaticAssets:  m.SkipStaticAssets(),
		}, nil
	})

	ui.ScopeAddEP.Register(mux, func(ctx context.Context, req ui.ScopeAddRequest) (ui.ScopeAddResponse, error) {
		rule, err := m.Add(ctx, req)
		if err != nil {
			return ui.ScopeAddResponse{}, err
		}
		return ui.ScopeAddResponse{Rule: rule}, nil
	})

	ui.ScopeDeleteEP.Register(mux, func(ctx context.Context, req ui.ScopeDeleteRequest) (ui.ScopeDeleteResponse, error) {
		if err := m.Delete(ctx, req.ID); err != nil {
			return ui.ScopeDeleteResponse{}, err
		}
		return ui.ScopeDeleteResponse{}, nil
	})

	ui.ScopeToggleEP.Register(mux, func(ctx context.Context, req ui.ScopeToggleRequest) (ui.ScopeToggleResponse, error) {
		if err := m.Toggle(ctx, req.ID, req.Enabled); err != nil {
			return ui.ScopeToggleResponse{}, err
		}
		return ui.ScopeToggleResponse{}, nil
	})

	ui.ScopeSettingsEP.Register(mux, func(_ context.Context, req ui.ScopeSettingsRequest) (ui.ScopeSettingsResponse, error) {
		if req.RecordInScopeOnly != nil {
			m.SetRecordInScopeOnly(*req.RecordInScopeOnly)
		}
		if req.SkipStaticAssets != nil {
			m.SetSkipStaticAssets(*req.SkipStaticAssets)
		}
		return ui.ScopeSettingsResponse{
			RecordInScopeOnly: m.RecordInScopeOnly(),
			SkipStaticAssets:  m.SkipStaticAssets(),
		}, nil
	})
}
