// Package repeater implements manual HTTP request crafting, replay, and persistent tab history.
package repeater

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
	"time"

	"github.com/empijei/srpc"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/netguard"
	"github.com/empijei/web-proxy/repeater/internal/repeaterdb"
	"github.com/empijei/web-proxy/ui"
)

const (
	defaultSendTimeout = 15 * time.Second
	maxSendTimeout     = 120 * time.Second
	defaultRawRequest  = "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n"
	repeaterProxyName  = "wapty:repeater"
	maxTabNamePathLen  = 28
)

// Service manages Repeater tabs, send history, and HTTP replay execution.
type Service struct {
	queries *repeaterdb.Queries
	rec     *history.Recorder
	allocID func() ui.RoundTripID
	now     func() time.Time
	blocker netguard.Blocker
}

// SetBlockedAuthorities configures host:port listeners (e.g. Wapty's own UI server)
// that Repeater refuses to send requests to.
func (s *Service) SetBlockedAuthorities(addrs ...string) {
	s.blocker.Set(addrs...)
}

// IsBlockedAuthority reports whether (scheme, authority) targets a blocked control-plane listener.
func (s *Service) IsBlockedAuthority(scheme, authority string) bool {
	return s.blocker.IsBlockedAuthority(scheme, authority)
}

// NewService initializes the Repeater SQLite schema on db and returns a Service.
// rec and allocID are optional; when provided, Repeater can clone tabs from
// History and log replayed exchanges back into History.
func NewService(ctx context.Context, db *sql.DB, rec *history.Recorder, allocID func() ui.RoundTripID) (*Service, error) {
	if _, err := db.ExecContext(ctx, repeaterdb.Schema); err != nil {
		return nil, fmt.Errorf("init repeater schema: %w", err)
	}
	return &Service{
		queries: repeaterdb.New(db),
		rec:     rec,
		allocID: allocID,
		now:     time.Now,
	}, nil
}

func tabFromDB(row repeaterdb.RepeaterTab) ui.RepeaterTab {
	return ui.RepeaterTab{
		ID:                row.ID,
		Name:              row.Name,
		Scheme:            row.Scheme,
		Host:              row.Host,
		Port:              int(row.Port),
		RawRequest:        row.RawRequest,
		SourceRoundTripID: ui.RoundTripID(row.SourceRoundTripID), //nolint:gosec // IDs are non-negative.
		CreatedAt:         row.CreatedAt,
	}
}

func exchangeFromDB(row repeaterdb.RepeaterHistory) ui.RepeaterExchange {
	return ui.RepeaterExchange{
		ID:                 row.ID,
		TabID:              row.TabID,
		Scheme:             row.Scheme,
		Host:               row.Host,
		Port:               int(row.Port),
		RawRequest:         row.RawRequest,
		RawResponse:        row.RawResponse,
		StatusCode:         int(row.StatusCode),
		DurationMS:         row.DurationMs,
		ResponseBytes:      row.ResponseBytes,
		HistoryRoundTripID: ui.RoundTripID(row.HistoryRoundTripID), //nolint:gosec // IDs are non-negative.
		SentAt:             row.SentAt,
	}
}

func splitHostAndPort(host string, port int) (cleanHost string, cleanPort int) {
	h := strings.TrimSpace(host)
	if h == "" {
		return "", port
	}
	if parsedHost, portStr, err := net.SplitHostPort(h); err == nil {
		if port == 0 {
			if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
				return parsedHost, p
			}
		}
		return parsedHost, port
	}
	return h, port
}

func targetAuthority(host string, port int) string {
	h, p := splitHostAndPort(host, port)
	if p > 0 {
		return net.JoinHostPort(h, strconv.Itoa(p))
	}
	return h
}

func normalizeScheme(scheme string) string {
	s := strings.ToLower(strings.TrimSpace(scheme))
	if s == "http" || s == "https" {
		return s
	}
	return "https"
}

// ListTabs returns all persisted Repeater tabs ordered by creation ID.
func (s *Service) ListTabs(ctx context.Context) ([]ui.RepeaterTab, error) {
	rows, err := s.queries.ListTabs(ctx)
	if err != nil {
		return nil, fmt.Errorf("list repeater tabs: %w", err)
	}
	tabs := make([]ui.RepeaterTab, len(rows))
	for i, row := range rows {
		tabs[i] = tabFromDB(row)
	}
	return tabs, nil
}

func (s *Service) populateFromHistory(ctx context.Context, id ui.RoundTripID, scheme, host, name string) (outScheme, outHost, outName, rawReq string, err error) {
	entry, err := s.rec.Get(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", "", "", &srpc.WireError{
				Code: http.StatusNotFound,
				Msg:  fmt.Sprintf("history entry %d not found", id),
			}
		}
		return "", "", "", "", err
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
	if name == "" {
		p := entry.Metadata.PathAndQuery
		if len(p) > maxTabNamePathLen {
			p = p[:maxTabNamePathLen] + "..."
		}
		name = fmt.Sprintf("#%d %s %s", entry.Metadata.ID, entry.Metadata.Method, p)
	}
	return scheme, host, name, rawReq, nil
}

// CreateTab creates and persists a new Repeater tab, optionally cloned from History.
func (s *Service) CreateTab(ctx context.Context, req ui.RepeaterCreateTabRequest) (ui.RepeaterTab, error) {
	scheme := strings.TrimSpace(req.Scheme)
	host := strings.TrimSpace(req.Host)
	port := req.Port
	rawReq := req.RawRequest
	name := strings.TrimSpace(req.Name)

	if req.SourceRoundTripID > 0 && rawReq == "" && s.rec != nil {
		var err error
		scheme, host, name, rawReq, err = s.populateFromHistory(ctx, req.SourceRoundTripID, scheme, host, name)
		if err != nil {
			return ui.RepeaterTab{}, err
		}
	}

	scheme = normalizeScheme(scheme)
	host, port = splitHostAndPort(host, port)
	if rawReq == "" {
		rawReq = defaultRawRequest
		if host == "" {
			host = "example.com"
		}
	}
	if name == "" {
		existing, err := s.queries.ListTabs(ctx)
		if err == nil {
			name = fmt.Sprintf("Tab %d", len(existing)+1)
		} else {
			name = "Tab 1"
		}
	}

	row, err := s.queries.InsertTab(ctx, repeaterdb.InsertTabParams{
		Name:              name,
		Scheme:            scheme,
		Host:              host,
		Port:              int64(port),
		RawRequest:        rawReq,
		SourceRoundTripID: int64(req.SourceRoundTripID), //nolint:gosec // IDs are non-negative.
		CreatedAt:         s.now(),
	})
	if err != nil {
		return ui.RepeaterTab{}, fmt.Errorf("insert repeater tab: %w", err)
	}
	return tabFromDB(row), nil
}

// UpdateTab updates a Repeater tab's metadata and draft raw request.
func (s *Service) UpdateTab(ctx context.Context, req ui.RepeaterUpdateTabRequest) (ui.RepeaterTab, error) {
	existing, err := s.queries.GetTab(ctx, req.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ui.RepeaterTab{}, &srpc.WireError{
				Code: http.StatusNotFound,
				Msg:  fmt.Sprintf("repeater tab %d not found", req.ID),
			}
		}
		return ui.RepeaterTab{}, fmt.Errorf("load repeater tab %d: %w", req.ID, err)
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = existing.Name
	}
	scheme := existing.Scheme
	if strings.TrimSpace(req.Scheme) != "" {
		scheme = normalizeScheme(req.Scheme)
	}
	host, port := splitHostAndPort(req.Host, req.Port)
	if host == "" {
		host = existing.Host
		if port == 0 {
			port = int(existing.Port)
		}
	}
	rawReq := req.RawRequest
	if rawReq == "" {
		rawReq = existing.RawRequest
	}

	row, err := s.queries.UpdateTab(ctx, repeaterdb.UpdateTabParams{
		Name:       name,
		Scheme:     scheme,
		Host:       host,
		Port:       int64(port),
		RawRequest: rawReq,
		ID:         req.ID,
	})
	if err != nil {
		return ui.RepeaterTab{}, fmt.Errorf("update repeater tab %d: %w", req.ID, err)
	}
	return tabFromDB(row), nil
}

// DeleteTab removes a Repeater tab and its send history.
func (s *Service) DeleteTab(ctx context.Context, id int64) error {
	if err := s.queries.DeleteTabHistory(ctx, id); err != nil {
		return fmt.Errorf("delete repeater tab %d history: %w", id, err)
	}
	if err := s.queries.DeleteTab(ctx, id); err != nil {
		return fmt.Errorf("delete repeater tab %d: %w", id, err)
	}
	return nil
}

// TabHistory returns all recorded send/receive exchanges for tabID.
func (s *Service) TabHistory(ctx context.Context, tabID int64) ([]ui.RepeaterExchange, error) {
	rows, err := s.queries.ListTabHistory(ctx, tabID)
	if err != nil {
		return nil, fmt.Errorf("list repeater history for tab %d: %w", tabID, err)
	}
	out := make([]ui.RepeaterExchange, len(rows))
	for i, row := range rows {
		out[i] = exchangeFromDB(row)
	}
	return out, nil
}

func normalizeRawRequest(raw string, fixContentLength bool) []byte {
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
		if i > 0 && fixContentLength {
			lower := strings.ToLower(line)
			if strings.HasPrefix(lower, "content-length:") || strings.HasPrefix(lower, "transfer-encoding:") {
				continue
			}
		}
		if i > 0 {
			buf.WriteString("\r\n")
		}
		buf.WriteString(line)
	}
	if fixContentLength && len(body) > 0 {
		buf.WriteString("\r\nContent-Length: ")
		buf.WriteString(strconv.Itoa(len(body)))
	}
	buf.WriteString("\r\n\r\n")
	buf.WriteString(body)
	return buf.Bytes()
}

const maxRepeaterBodyBytes = 16 * 1024 * 1024

func dumpCleanResponse(resp *http.Response) (raw string, bodyLen int64, err error) {
	var bodyBytes []byte
	if resp.Body != nil {
		bodyBytes, err = io.ReadAll(io.LimitReader(resp.Body, maxRepeaterBodyBytes))
		if err != nil {
			return "", 0, fmt.Errorf("read response body: %w", err)
		}
	}

	clone := *resp
	clone.TransferEncoding = nil
	clone.Header = resp.Header.Clone()
	clone.Header.Del("Transfer-Encoding")
	clone.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	clone.ContentLength = int64(len(bodyBytes))
	clone.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))

	dumped, err := httputil.DumpResponse(&clone, true)
	if err != nil {
		return "", 0, fmt.Errorf("dump response: %w", err)
	}
	return string(dumped), int64(len(bodyBytes)), nil
}

// Send executes a crafted raw HTTP request, records the exchange in the tab's
// send history, updates the tab's draft, and optionally records it in History.
func (s *Service) Send(ctx context.Context, req ui.RepeaterSendRequest) (ui.RepeaterSendResponse, error) {
	existing, err := s.queries.GetTab(ctx, req.TabID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ui.RepeaterSendResponse{}, &srpc.WireError{
				Code: http.StatusNotFound,
				Msg:  fmt.Sprintf("repeater tab %d not found", req.TabID),
			}
		}
		return ui.RepeaterSendResponse{}, fmt.Errorf("load repeater tab %d: %w", req.TabID, err)
	}

	scheme := normalizeScheme(req.Scheme)
	host, port := splitHostAndPort(req.Host, req.Port)
	if host == "" {
		return ui.RepeaterSendResponse{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  "target host is required",
		}
	}
	if strings.TrimSpace(req.RawRequest) == "" {
		return ui.RepeaterSendResponse{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  "raw HTTP request is required",
		}
	}

	normalized := normalizeRawRequest(req.RawRequest, !req.KeepContentLength)
	parsed, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(normalized)))
	if err != nil {
		return ui.RepeaterSendResponse{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  fmt.Sprintf("parse HTTP request: %v", err),
		}
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(parsed.Body, maxRepeaterBodyBytes))
	_ = parsed.Body.Close()
	if err != nil {
		return ui.RepeaterSendResponse{}, &srpc.WireError{
			Code: http.StatusBadRequest,
			Msg:  fmt.Sprintf("read HTTP request body: %v", err),
		}
	}

	authority := targetAuthority(host, port)
	if s.blocker.IsBlockedAuthority(scheme, authority) {
		return ui.RepeaterSendResponse{}, &srpc.WireError{
			Code: http.StatusForbidden,
			Msg:  fmt.Sprintf("target %s://%s matches Wapty's own control plane and is blocked", scheme, authority),
		}
	}
	parsed.URL.Scheme = scheme
	parsed.URL.Host = authority
	parsed.RequestURI = ""
	if parsed.Host == "" {
		parsed.Host = authority
	}
	if len(bodyBytes) > 0 {
		parsed.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	} else {
		parsed.Body = http.NoBody
	}
	if !req.KeepContentLength {
		parsed.ContentLength = int64(len(bodyBytes))
		if len(bodyBytes) > 0 {
			parsed.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))
		} else {
			parsed.Header.Del("Content-Length")
		}
	}
	parsed.TransferEncoding = nil
	parsed.Header.Del("Transfer-Encoding")

	timeout := defaultSendTimeout
	if req.TimeoutMS > 0 {
		timeout = min(time.Duration(req.TimeoutMS)*time.Millisecond, maxSendTimeout)
	}

	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext: s.blocker.DialContext(&net.Dialer{Timeout: timeout}),
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true, //nolint:gosec // Pentesting repeater intentionally supports self-signed targets.
			},
		},
	}
	defer client.CloseIdleConnections()
	if !req.FollowRedirects {
		client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	} else {
		client.CheckRedirect = func(nextReq *http.Request, via []*http.Request) error {
			if len(via) >= 10 { //nolint:mnd // Standard redirect hop limit.
				return errors.New("stopped after 10 redirects")
			}
			if s.blocker.IsBlockedAuthority(nextReq.URL.Scheme, nextReq.URL.Host) {
				return fmt.Errorf("redirect target %s matches Wapty's own control plane and is blocked", nextReq.URL.Host)
			}
			return nil
		}
	}

	outReq := parsed.WithContext(ctx)
	sentAt := s.now()
	start := time.Now()
	resp, err := client.Do(outReq)
	durationMS := time.Since(start).Milliseconds()
	if err != nil {
		return ui.RepeaterSendResponse{}, &srpc.WireError{
			Code: http.StatusBadGateway,
			Msg:  fmt.Sprintf("send request to %s://%s: %v", scheme, authority, err),
		}
	}
	defer func() { _ = resp.Body.Close() }()

	rawResp, bodyLen, err := dumpCleanResponse(resp)
	if err != nil {
		return ui.RepeaterSendResponse{}, fmt.Errorf("dump repeater response: %w", err)
	}

	var histID ui.RoundTripID
	if req.RecordInHistory && s.rec != nil && s.allocID != nil {
		histID = s.allocID()
		pq := parsed.URL.Path
		if parsed.URL.RawQuery != "" {
			pq += "?" + parsed.URL.RawQuery
		}
		meta := ui.HistoryMetadataResponse{
			ID:           histID,
			Scheme:       scheme,
			Host:         parsed.Host,
			Method:       parsed.Method,
			PathAndQuery: pq,
			StatusCode:   resp.StatusCode,
			ContentType:  resp.Header.Get("Content-Type"),
			StartedAt:    sentAt,
			ProxyName:    repeaterProxyName,
		}
		if err := s.rec.RecordExternal(ctx, meta, string(normalized), rawResp); err != nil {
			return ui.RepeaterSendResponse{}, fmt.Errorf("record repeater exchange in history: %w", err)
		}
	}

	updatedTab, err := s.queries.UpdateTab(ctx, repeaterdb.UpdateTabParams{
		Name:       existing.Name,
		Scheme:     scheme,
		Host:       host,
		Port:       int64(port),
		RawRequest: req.RawRequest,
		ID:         req.TabID,
	})
	if err != nil {
		return ui.RepeaterSendResponse{}, fmt.Errorf("update repeater tab draft: %w", err)
	}

	exRow, err := s.queries.InsertExchange(ctx, repeaterdb.InsertExchangeParams{
		TabID:              req.TabID,
		Scheme:             scheme,
		Host:               host,
		Port:               int64(port),
		RawRequest:         req.RawRequest,
		RawResponse:        rawResp,
		StatusCode:         int64(resp.StatusCode),
		DurationMs:         durationMS,
		ResponseBytes:      bodyLen,
		HistoryRoundTripID: int64(histID),
		SentAt:             sentAt,
	})
	if err != nil {
		return ui.RepeaterSendResponse{}, fmt.Errorf("insert repeater exchange: %w", err)
	}

	return ui.RepeaterSendResponse{
		Exchange: exchangeFromDB(exRow),
		Tab:      tabFromDB(updatedTab),
	}, nil
}

// RegisterAPI registers all Repeater sRPC endpoints on mux.
func (s *Service) RegisterAPI(mux srpc.Mux) {
	ui.RepeaterListTabsEP.Register(mux, func(ctx context.Context, _ ui.RepeaterListTabsRequest) (ui.RepeaterListTabsResponse, error) {
		tabs, err := s.ListTabs(ctx)
		if err != nil {
			return ui.RepeaterListTabsResponse{}, err
		}
		return ui.RepeaterListTabsResponse{Tabs: tabs}, nil
	})

	ui.RepeaterCreateTabEP.Register(mux, func(ctx context.Context, req ui.RepeaterCreateTabRequest) (ui.RepeaterTabResponse, error) {
		tab, err := s.CreateTab(ctx, req)
		if err != nil {
			return ui.RepeaterTabResponse{}, err
		}
		return ui.RepeaterTabResponse{Tab: tab}, nil
	})

	ui.RepeaterUpdateTabEP.Register(mux, func(ctx context.Context, req ui.RepeaterUpdateTabRequest) (ui.RepeaterTabResponse, error) {
		tab, err := s.UpdateTab(ctx, req)
		if err != nil {
			return ui.RepeaterTabResponse{}, err
		}
		return ui.RepeaterTabResponse{Tab: tab}, nil
	})

	ui.RepeaterDeleteTabEP.Register(mux, func(ctx context.Context, req ui.RepeaterDeleteTabRequest) (ui.RepeaterDeleteTabResponse, error) {
		if err := s.DeleteTab(ctx, req.ID); err != nil {
			return ui.RepeaterDeleteTabResponse{}, err
		}
		return ui.RepeaterDeleteTabResponse{}, nil
	})

	ui.RepeaterHistoryEP.Register(mux, func(ctx context.Context, req ui.RepeaterHistoryRequest) (ui.RepeaterHistoryResponse, error) {
		exchanges, err := s.TabHistory(ctx, req.TabID)
		if err != nil {
			return ui.RepeaterHistoryResponse{}, err
		}
		return ui.RepeaterHistoryResponse{Exchanges: exchanges}, nil
	})

	ui.RepeaterSendEP.Register(mux, func(ctx context.Context, req ui.RepeaterSendRequest) (ui.RepeaterSendResponse, error) {
		return s.Send(ctx, req)
	})
}
