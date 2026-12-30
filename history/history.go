// Package history provides utilities to record and serve proxy traffic.
package history

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/empijei/web-proxy/history/internal/historydb"
	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/ui"
)

const (
	getUntilPageSize    = 256
	defaultSearchLimit  = 200
	maxSearchLimit      = 1000
	maxHistoryBodyBytes = 16 * 1024 * 1024
)

type combinedReadCloser struct {
	io.Reader
	io.Closer
}

func readBoundedPrefix(body io.ReadCloser, maxBytes int64) (prefix []byte, restored io.ReadCloser, truncated bool, err error) {
	if body == nil || body == http.NoBody {
		return nil, body, false, nil
	}
	buf, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if err != nil {
		return buf, combinedReadCloser{Reader: io.MultiReader(bytes.NewReader(buf), body), Closer: body}, false, err
	}
	if int64(len(buf)) > maxBytes {
		return buf[:maxBytes], combinedReadCloser{Reader: io.MultiReader(bytes.NewReader(buf), body), Closer: body}, true, nil
	}
	_ = body.Close()
	return buf, io.NopCloser(bytes.NewReader(buf)), false, nil
}

func dumpRequestBounded(req *http.Request) ([]byte, error) {
	head, err := httputil.DumpRequest(req, false)
	if err != nil {
		return nil, err
	}
	prefix, restored, truncated, err := readBoundedPrefix(req.Body, maxHistoryBodyBytes)
	req.Body = restored
	if err != nil {
		return head, err
	}
	if len(prefix) == 0 {
		return head, nil
	}
	var out bytes.Buffer
	out.Grow(len(head) + len(prefix) + 64) //nolint:mnd // Small slack for truncation suffix.
	out.Write(head)
	out.Write(prefix)
	if truncated {
		out.WriteString("\n... [body truncated at 16 MiB]")
	}
	return out.Bytes(), nil
}

func dumpResponseBounded(resp *http.Response) ([]byte, error) {
	head, err := httputil.DumpResponse(resp, false)
	if err != nil {
		return nil, err
	}
	prefix, restored, truncated, err := readBoundedPrefix(resp.Body, maxHistoryBodyBytes)
	resp.Body = restored
	if err != nil {
		return head, err
	}
	if len(prefix) == 0 {
		return head, nil
	}
	var out bytes.Buffer
	out.Grow(len(head) + len(prefix) + 64) //nolint:mnd // Small slack for truncation suffix.
	out.Write(head)
	out.Write(prefix)
	if truncated {
		out.WriteString("\n... [body truncated at 16 MiB]")
	}
	return out.Bytes(), nil
}

// Entry is an entry in the history.
type Entry struct {
	Metadata         ui.HistoryMetadataResponse
	originalRequest  string
	editedRequest    string
	originalResponse string
	editedResponse   string
}

// OriginalRequest returns the string representation of the unmodified request.
func (e *Entry) OriginalRequest() string { return e.originalRequest }

// EditedRequest returns the string representation of the modified request, if any.
func (e *Entry) EditedRequest() string { return e.editedRequest }

// OriginalResponse returns the string representation of the unmodified response.
func (e *Entry) OriginalResponse() string { return e.originalResponse }

// EditedResponse returns the string representation of the modified response, if any.
func (e *Entry) EditedResponse() string { return e.editedResponse }

func entryFromDB(row historydb.HistoryEntry) Entry {
	return Entry{
		Metadata: ui.HistoryMetadataResponse{
			ID:             ui.RoundTripID(row.ID), //nolint:gosec // IDs are non-negative.
			Scheme:         row.Scheme,
			Host:           row.Host,
			Method:         row.Method,
			PathAndQuery:   row.PathAndQuery,
			StatusCode:     int(row.StatusCode),
			ContentType:    row.ContentType,
			StartedAt:      row.StartedAt,
			ProxyName:      row.ProxyName,
			RequestEdited:  row.RequestEdited,
			ResponseEdited: row.ResponseEdited,
		},
		originalRequest:  row.OriginalRequest,
		editedRequest:    row.EditedRequest,
		originalResponse: row.OriginalResponse,
		editedResponse:   row.EditedResponse,
	}
}

func overViewString(to ui.HistoryMetadataResponse) string {
	return fmt.Sprintf("%s %s://%s", to.Method, to.Scheme, path.Join(to.Host, to.PathAndQuery))
}

type skipRecordKeyType struct{}

var skipRecordKey = proxy.RoundTripKey[skipRecordKeyType, bool]{}

type pendingRecord struct {
	meta          ui.HistoryMetadataResponse
	origReq       string
	editedReq     string
	requestEdited bool
}

type pendingRecordKeyType struct{}

var pendingRecordKey = proxy.RoundTripKey[pendingRecordKeyType, *pendingRecord]{}

// Recorder allows to record proxy history backed by SQLite.
type Recorder struct {
	now   func() time.Time
	close chan struct{}

	queries *historydb.Queries

	mu                sync.RWMutex
	scopeCheck        func(scheme, host, reqPath string) bool
	recordInScopeOnly func() bool
	skipStaticAssets  func() bool
	generateEvts      atomic.Bool
	evt               chan Entry
}

// SetScope configures an optional scope checker and record-in-scope-only predicate.
func (r *Recorder) SetScope(check func(scheme, host, reqPath string) bool, recordInScopeOnly func() bool) {
	r.mu.Lock()
	r.scopeCheck = check
	r.recordInScopeOnly = recordInScopeOnly
	r.mu.Unlock()
}

// SetSkipStaticAssets configures a predicate controlling whether non-security
// static assets (images, CSS, audio, video, fonts) are skipped from SQLite
// history recording. When nil, static assets are skipped by default.
func (r *Recorder) SetSkipStaticAssets(skip func() bool) {
	r.mu.Lock()
	r.skipStaticAssets = skip
	r.mu.Unlock()
}

func (r *Recorder) shouldSkipStaticAssets() bool {
	r.mu.RLock()
	fn := r.skipStaticAssets
	r.mu.RUnlock()
	if fn == nil {
		return true
	}
	return fn()
}

// NewRecorder constructs a new recorder backed by db and initializes the schema if needed.
func NewRecorder(ctx context.Context, db *sql.DB) (*Recorder, error) {
	if _, err := db.ExecContext(ctx, historydb.Schema); err != nil {
		return nil, fmt.Errorf("init history schema: %w", err)
	}
	return &Recorder{
		now:     time.Now,
		close:   make(chan struct{}),
		queries: historydb.New(db),
	}, nil
}

// LastID returns the highest recorded RoundTripID, or 0 if no entries exist.
func (r *Recorder) LastID(ctx context.Context) (ui.RoundTripID, error) {
	maxID, err := r.queries.GetMaxID(ctx)
	if err != nil {
		return 0, fmt.Errorf("get max history ID: %w", err)
	}
	return ui.RoundTripID(maxID), nil //nolint:gosec // IDs are non-negative.
}

// MiddleWare returns the middleware to use on a proxy Intercept.
func (r *Recorder) MiddleWare() (proxy.RequestInterceptorMiddleWare, proxy.ResponseInterceptorMiddleWare) {
	return r.onReq, r.onResp
}

// Get returns the specified entry.
func (r *Recorder) Get(ctx context.Context, id ui.RoundTripID) (Entry, error) {
	row, err := r.queries.GetEntry(ctx, int64(id)) //nolint:gosec // If we have more than maxint64 requests we have bigger issues.
	if err != nil {
		return Entry{}, fmt.Errorf("get history entry %d: %w", id, err)
	}
	return entryFromDB(row), nil
}

// GetAll returns the entire state, sorted by ID.
func (r *Recorder) GetAll(ctx context.Context) ([]Entry, error) {
	rows, err := r.queries.ListEntries(ctx)
	if err != nil {
		return nil, fmt.Errorf("list history entries: %w", err)
	}
	ret := make([]Entry, len(rows))
	for i, row := range rows {
		ret[i] = entryFromDB(row)
	}
	return ret, nil
}

// Search returns history metadata matching the provided filters, sorted by ID.
func (r *Recorder) Search(ctx context.Context, req ui.HistorySearchRequest) (ui.HistorySearchResponse, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	if limit > maxSearchLimit {
		limit = maxSearchLimit
	}

	r.mu.RLock()
	scopeCheck := r.scopeCheck
	r.mu.RUnlock()
	filterScope := req.InScopeOnly && scopeCheck != nil

	afterID := int64(req.AfterID) //nolint:gosec // If we have more than maxint64 requests we have bigger issues.
	var entries []ui.HistoryMetadataResponse
	hasMore := false

	for {
		rows, err := r.queries.SearchMetadata(ctx, historydb.SearchMetadataParams{
			AfterID:     afterID,
			Host:        req.Host,
			Method:      req.Method,
			StatusMin:   int64(req.StatusMin),
			StatusMax:   int64(req.StatusMax),
			ContentType: req.ContentType,
			Query:       req.Query,
			PageSize:    int64(limit) + 1,
		})
		if err != nil {
			return ui.HistorySearchResponse{}, fmt.Errorf("search history entries: %w", err)
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			afterID = row.ID
			if filterScope {
				reqPath, _, _ := strings.Cut(row.PathAndQuery, "?")
				if !scopeCheck(row.Scheme, row.Host, reqPath) {
					continue
				}
			}
			if len(entries) == limit {
				hasMore = true
				break
			}
			entries = append(entries, ui.HistoryMetadataResponse{
				ID:             ui.RoundTripID(row.ID), //nolint:gosec // IDs are non-negative.
				Scheme:         row.Scheme,
				Host:           row.Host,
				Method:         row.Method,
				PathAndQuery:   row.PathAndQuery,
				StatusCode:     int(row.StatusCode),
				ContentType:    row.ContentType,
				StartedAt:      row.StartedAt,
				ProxyName:      row.ProxyName,
				RequestEdited:  row.RequestEdited,
				ResponseEdited: row.ResponseEdited,
			})
		}
		if hasMore || len(rows) <= limit {
			break
		}
	}
	if entries == nil {
		entries = []ui.HistoryMetadataResponse{}
	}
	return ui.HistorySearchResponse{
		Entries: entries,
		HasMore: hasMore,
	}, nil
}

type sitemapAgg struct {
	ep           ui.SitemapEndpoint
	methods      map[string]struct{}
	statuses     map[int]struct{}
	params       map[string]struct{}
	contentTypes map[string]struct{}
}

func (a *sitemapAgg) addRow(row historydb.ListEntryMetadataRow, rawQuery string) {
	a.ep.Count++
	id := ui.RoundTripID(row.ID) //nolint:gosec // IDs are non-negative.
	if id > a.ep.LastSeenID {
		a.ep.LastSeenID = id
	}
	if row.RequestEdited || row.ResponseEdited {
		a.ep.HasEditedData = true
	}
	if row.Method != "" {
		a.methods[row.Method] = struct{}{}
	}
	if row.StatusCode > 0 {
		a.statuses[int(row.StatusCode)] = struct{}{}
	}
	if ct := strings.TrimSpace(strings.Split(row.ContentType, ";")[0]); ct != "" {
		a.contentTypes[ct] = struct{}{}
	}
	if rawQuery != "" {
		if vals, err := url.ParseQuery(rawQuery); err == nil {
			for param := range vals {
				a.params[param] = struct{}{}
			}
		}
	}
}

func (a *sitemapAgg) finalize() ui.SitemapEndpoint {
	for m := range a.methods {
		a.ep.Methods = append(a.ep.Methods, m)
	}
	slices.Sort(a.ep.Methods)
	for st := range a.statuses {
		a.ep.StatusCodes = append(a.ep.StatusCodes, st)
	}
	slices.Sort(a.ep.StatusCodes)
	for p := range a.params {
		a.ep.QueryParams = append(a.ep.QueryParams, p)
	}
	slices.Sort(a.ep.QueryParams)
	for ct := range a.contentTypes {
		a.ep.ContentTypes = append(a.ep.ContentTypes, ct)
	}
	slices.Sort(a.ep.ContentTypes)
	return a.ep
}

// Sitemap returns a compact deduplicated endpoint summary grouped by (scheme, host, path).
func (r *Recorder) Sitemap(ctx context.Context, req ui.HistorySitemapRequest) (ui.HistorySitemapResponse, error) {
	rows, err := r.queries.ListEntryMetadata(ctx)
	if err != nil {
		return ui.HistorySitemapResponse{}, fmt.Errorf("list entries for sitemap: %w", err)
	}

	r.mu.RLock()
	scopeCheck := r.scopeCheck
	r.mu.RUnlock()

	type epKey struct{ scheme, host, path string }
	hostSet := map[string]struct{}{}
	aggMap := map[epKey]*sitemapAgg{}
	var order []epKey
	hostFilter := strings.ToLower(strings.TrimSpace(req.Host))

	for _, row := range rows {
		if hostFilter != "" && !strings.Contains(strings.ToLower(row.Host), hostFilter) {
			continue
		}
		reqPath, rawQuery, _ := strings.Cut(row.PathAndQuery, "?")
		if req.InScopeOnly && scopeCheck != nil && !scopeCheck(row.Scheme, row.Host, reqPath) {
			continue
		}
		hostSet[row.Host] = struct{}{}
		k := epKey{scheme: row.Scheme, host: row.Host, path: reqPath}
		agg, ok := aggMap[k]
		if !ok {
			agg = &sitemapAgg{
				ep:           ui.SitemapEndpoint{Scheme: row.Scheme, Host: row.Host, Path: reqPath},
				methods:      map[string]struct{}{},
				statuses:     map[int]struct{}{},
				params:       map[string]struct{}{},
				contentTypes: map[string]struct{}{},
			}
			aggMap[k] = agg
			order = append(order, k)
		}
		agg.addRow(row, rawQuery)
	}

	hosts := make([]string, 0, len(hostSet))
	for h := range hostSet {
		hosts = append(hosts, h)
	}
	slices.Sort(hosts)

	endpoints := make([]ui.SitemapEndpoint, 0, len(order))
	for _, k := range order {
		endpoints = append(endpoints, aggMap[k].finalize())
	}

	return ui.HistorySitemapResponse{
		Hosts:     hosts,
		Endpoints: endpoints,
	}, nil
}

// unsafeGetUntilLast must be called while holding r.mu.
func (r *Recorder) unsafeGetUntilLast(ctx context.Context) <-chan Entry {
	maxID, err := r.queries.GetMaxID(ctx)
	if err != nil {
		l.Errorf("Cannot get max history ID: %v", err)
		ch := make(chan Entry)
		close(ch)
		return ch
	}
	return r.GetUntil(ctx, ui.RoundTripID(maxID)+1) //nolint:gosec // IDs are non-negative.
}

// GetUntil returns the entire state, up until the given roundtrip, excluded.
func (r *Recorder) GetUntil(ctx context.Context, until ui.RoundTripID) <-chan Entry {
	ret := make(chan Entry)
	go func() {
		defer close(ret)
		var afterID int64
		untilID := int64(until) //nolint:gosec // If we have more than maxint64 requests we have bigger issues.
		for {
			rows, err := r.queries.ListEntriesRange(ctx, historydb.ListEntriesRangeParams{
				AfterID:  afterID,
				UntilID:  untilID,
				PageSize: getUntilPageSize,
			})
			if err != nil {
				if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
					l.Errorf("Cannot list history entries: %v", err)
				}
				return
			}
			if len(rows) == 0 {
				return
			}
			for _, row := range rows {
				afterID = row.ID
				select {
				case <-ctx.Done():
					return
				case ret <- entryFromDB(row):
				}
			}
			if len(rows) < getUntilPageSize {
				return
			}
		}
	}()
	return ret
}

// Events return the events channel. Only one consumer should be reading events
// from the returned channel, multi-casting should be done by the caller.
//
// If consumers are too slow at processing events, the recorder will block.
func (r *Recorder) Events() <-chan Entry {
	if !r.generateEvts.CompareAndSwap(false, true) {
		panic("(*history.Recoder).Events() called multiple times")
	}
	r.evt = make(chan Entry)
	return r.evt
}

// Stop stops the recorder.
func (r *Recorder) Stop() {
	close(r.close)
}

// RecordExternal persists a completed non-proxy roundtrip (e.g. from Repeater
// or an AI agent) into SQLite history and emits it to live Events() subscribers.
func (r *Recorder) RecordExternal(ctx context.Context, meta ui.HistoryMetadataResponse, rawReq, rawResp string) error {
	if meta.StartedAt.IsZero() {
		meta.StartedAt = r.now()
	}
	id := int64(meta.ID) //nolint:gosec // If we have more than maxint64 requests we have bigger issues.

	r.mu.Lock()
	err := r.queries.InsertRequest(ctx, historydb.InsertRequestParams{
		ID:              id,
		Scheme:          meta.Scheme,
		Host:            meta.Host,
		Method:          meta.Method,
		PathAndQuery:    meta.PathAndQuery,
		StartedAt:       meta.StartedAt,
		ProxyName:       meta.ProxyName,
		OriginalRequest: rawReq,
	})
	if err == nil {
		err = r.queries.UpdateResponse(ctx, historydb.UpdateResponseParams{
			StatusCode:       int64(meta.StatusCode),
			ContentType:      meta.ContentType,
			OriginalResponse: rawResp,
			ID:               id,
		})
	}
	r.mu.Unlock()
	if err != nil {
		return fmt.Errorf("record external history entry %d: %w", meta.ID, err)
	}

	if r.generateEvts.Load() {
		entry := Entry{
			Metadata:         meta,
			originalRequest:  rawReq,
			originalResponse: rawResp,
		}
		select {
		case r.evt <- entry:
		case <-r.close:
		}
	}
	return nil
}

func (r *Recorder) onReq(ri proxy.RequestInterceptor) proxy.RequestInterceptor {
	return func(rt *proxy.RoundTrip, req *http.Request) *http.Response {
		r.mu.RLock()
		scopeCheck := r.scopeCheck
		recordInScopeOnly := r.recordInScopeOnly
		r.mu.RUnlock()
		if recordInScopeOnly != nil && recordInScopeOnly() && scopeCheck != nil {
			host := req.URL.Host
			if host == "" {
				host = req.Host
			}
			if !scopeCheck(req.URL.Scheme, host, req.URL.Path) {
				skipRecordKey.Set(rt, true)
				return ri(rt, req)
			}
		}

		var qs string
		if req.URL.RawQuery != "" {
			qs = "?"
		}
		meta := ui.HistoryMetadataResponse{
			ID:           rt.ID,
			Scheme:       req.URL.Scheme,
			Host:         req.Host,
			Method:       req.Method,
			PathAndQuery: req.URL.Path + qs + req.URL.RawQuery,
			StartedAt:    r.now(),
			ProxyName:    rt.ProxyName,
		}
		buf, err := dumpRequestBounded(req)
		if err != nil {
			buf = nil
			l.Errorf("Cannot dump request: %q: %v", overViewString(meta), err)
		}

		pr := &pendingRecord{
			meta:    meta,
			origReq: string(buf),
		}
		pendingRecordKey.Set(rt, pr)

		resp := ri(rt, req)

		if !rt.RequestEdited {
			return resp
		}

		buf, err = dumpRequestBounded(req)
		if err != nil {
			buf = nil
			l.Errorf("Cannot dump modified request: %q: %v", overViewString(meta), err)
		}
		pr.editedReq = string(buf)
		pr.requestEdited = true
		return resp
	}
}

func (r *Recorder) onResp(ri proxy.ResponseInterceptor) proxy.ResponseInterceptor {
	return func(rt *proxy.RoundTrip, resp *http.Response) {
		if resp == nil {
			return
		}
		if skip, _ := skipRecordKey.Get(rt); skip {
			ri(rt, resp)
			return
		}
		pr, ok := pendingRecordKey.Get(rt)
		if !ok || pr == nil {
			ri(rt, resp)
			return
		}

		contentType := resp.Header.Get("Content-Type")
		statusCode := resp.StatusCode
		skipStatic := r.shouldSkipStaticAssets() &&
			!pr.requestEdited &&
			IsNonSecurityAsset(pr.meta.Method, pr.meta.PathAndQuery, contentType, statusCode)
		if skipStatic {
			ri(rt, resp)
			if !rt.ResponseEdited {
				return
			}
			// Response was explicitly modified (e.g. Match & Replace or Intercept);
			// fall through and record it so edited traffic is never silently lost.
		}

		ctx := context.Background()
		if resp.Request != nil {
			ctx = context.WithoutCancel(resp.Request.Context())
		}

		var origResp string
		if !skipStatic {
			buf, err := dumpResponseBounded(resp)
			if err != nil {
				buf = nil
				l.Errorf("Cannot dump response for roundtrip %d: %v", rt.ID, err)
			}
			origResp = string(buf)
			ri(rt, resp)
		}

		var editedResp string
		if rt.ResponseEdited {
			buf, err := dumpResponseBounded(resp)
			if err != nil {
				buf = nil
				l.Errorf("Cannot dump modified response for roundtrip %d: %v", rt.ID, err)
			}
			editedResp = string(buf)
			if skipStatic {
				origResp = editedResp
			}
		}

		r.persistCompleted(ctx, rt.ID, pr, statusCode, contentType, origResp, editedResp, rt.ResponseEdited)
	}
}

func (r *Recorder) persistCompleted(
	ctx context.Context,
	rtID ui.RoundTripID,
	pr *pendingRecord,
	statusCode int,
	contentType, origResp, editedResp string,
	respEdited bool,
) {
	id := int64(rtID) //nolint:gosec // If we have more than maxint64 requests we have bigger issues.
	r.mu.Lock()
	err := r.queries.InsertRequest(ctx, historydb.InsertRequestParams{
		ID:              id,
		Scheme:          pr.meta.Scheme,
		Host:            pr.meta.Host,
		Method:          pr.meta.Method,
		PathAndQuery:    pr.meta.PathAndQuery,
		StartedAt:       pr.meta.StartedAt,
		ProxyName:       pr.meta.ProxyName,
		OriginalRequest: pr.origReq,
	})
	if err == nil && pr.requestEdited {
		err = r.queries.UpdateEditedRequest(ctx, historydb.UpdateEditedRequestParams{
			EditedRequest: pr.editedReq,
			ID:            id,
		})
	}
	if err == nil {
		err = r.queries.UpdateResponse(ctx, historydb.UpdateResponseParams{
			StatusCode:       int64(statusCode),
			ContentType:      contentType,
			OriginalResponse: origResp,
			ID:               id,
		})
	}
	if err == nil && respEdited {
		err = r.queries.UpdateEditedResponse(ctx, historydb.UpdateEditedResponseParams{
			EditedResponse: editedResp,
			ID:             id,
		})
	}
	r.mu.Unlock()
	if err != nil {
		l.Errorf("Cannot store history entry for roundtrip %d: %v", rtID, err)
		return
	}

	if r.generateEvts.Load() {
		meta := pr.meta
		meta.StatusCode = statusCode
		meta.ContentType = contentType
		meta.RequestEdited = pr.requestEdited
		meta.ResponseEdited = respEdited
		entry := Entry{
			Metadata:         meta,
			originalRequest:  pr.origReq,
			editedRequest:    pr.editedReq,
			originalResponse: origResp,
			editedResponse:   editedResp,
		}
		select {
		case r.evt <- entry:
		case <-r.close:
		}
	}
}
