// Package wapty implements a simple Web Application Penetration Testing suite.
package wapty

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/empijei/web-proxy/agent"
	"github.com/empijei/web-proxy/collab"
	"github.com/empijei/web-proxy/fuzzer"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/intercept"
	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/mcp"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/repeater"
	"github.com/empijei/web-proxy/rewrite"
	"github.com/empijei/web-proxy/scope"
	"github.com/empijei/web-proxy/ui"
	"github.com/empijei/web-proxy/ui/api"
	"github.com/empijei/web-proxy/ws"
)

const (
	// DefaultProxyAddr is the default listen address for the MITM proxy.
	DefaultProxyAddr = "127.0.0.1:8989"
	// DefaultUIAddr is the default listen address for the Web UI and API server.
	DefaultUIAddr = "127.0.0.1:8080"

	magicProxyHost     = "wapty"
	readHeaderTimeout  = 10 * time.Second
	idleTimeout        = 60 * time.Second
	maxHeaderBytes     = 1 << 20
	maxAPIBodyBytes    = 32 * 1024 * 1024
	shutdownTimeout    = 5 * time.Second
	defaultProjectName = "default"
)

// Config controls how Wapty runs.
type Config struct {
	// DataDir stores the CA certificate/key and SQLite project databases.
	DataDir string
	// ProjectName selects the SQLite project DB ("default" uses history.db; custom names use <name>.wapty.db).
	ProjectName string
	// ProxyAddr is the listen address for the MITM HTTP/HTTPS proxy.
	ProxyAddr string
	// UIAddr is the listen address for the Web UI and sRPC API server.
	UIAddr string
	// DevUIDir, if non-empty, serves UI files from disk instead of embedded assets.
	DevUIDir string
	// AuthToken, if non-empty, protects /api/* and /mcp endpoints with a Bearer token or HttpOnly session cookie.
	AuthToken string
	// ProxyAuth, if non-empty ("user:pass"), requires Basic Proxy-Authorization on MITM proxy requests.
	ProxyAuth string
	// AllowedHosts is an optional comma-separated list of additional Host headers accepted by the UI server.
	AllowedHosts string
	// VerifyUpstreamTLS, when true, validates upstream HTTPS/WSS server certificates in the MITM proxy.
	VerifyUpstreamTLS bool
}

func resolveProjectDB(dataDir, project string) (projectName, dbPath string) {
	p := strings.TrimSpace(project)
	if p == "" || p == defaultProjectName || p == "history" {
		return defaultProjectName, filepath.Join(dataDir, "history.db")
	}
	clean := filepath.Base(p)
	clean = strings.TrimSuffix(clean, ".wapty.db")
	clean = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, clean)
	clean = strings.Trim(clean, "-")
	if clean == "" {
		return defaultProjectName, filepath.Join(dataDir, "history.db")
	}
	return clean, filepath.Join(dataDir, clean+".wapty.db")
}

func discoverProjects(dataDir string) []string {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return []string{defaultProjectName}
	}
	var projects []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if name == "history.db" {
			projects = append(projects, defaultProjectName)
		} else if trimmed, ok := strings.CutSuffix(name, ".wapty.db"); ok {
			projects = append(projects, trimmed)
		}
	}
	if len(projects) == 0 {
		projects = append(projects, defaultProjectName)
	}
	slices.Sort(projects)
	return slices.Compact(projects)
}

func (c Config) withDefaults() Config {
	if c.ProxyAddr == "" {
		c.ProxyAddr = DefaultProxyAddr
	}
	if c.UIAddr == "" {
		c.UIAddr = DefaultUIAddr
	}
	return c
}

type activeSession struct {
	projectName string
	dbPath      string
	cancel      context.CancelFunc

	db  *sql.DB
	rec *history.Recorder
	sm  *scope.Manager
	ie  *intercept.Engine
	rw  *rewrite.Engine
	rep *repeater.Service
	col *collab.Service
	wsr *ws.Recorder
	fz  *fuzzer.Service
	ag  *agent.Service
	mcp *mcp.Server

	apiMux *http.ServeMux
	reqMW  proxy.RequestInterceptor
	respMW proxy.ResponseInterceptor
}

func (s *activeSession) close() {
	s.cancel()
	s.ie.Stop()
	s.col.Stop()
	s.wsr.Stop()
	s.rec.Stop()
	if err := s.db.Close(); err != nil {
		l.Errorf("Close project db %s: %v", s.dbPath, err)
	}
}

type sessionHub struct {
	cfg       Config
	certPEM   []byte
	spkiPin   string
	proxyAddr string
	uiAddr    string
	p         *proxy.Proxy
	switchMu  sync.Mutex
	cur       atomic.Pointer[activeSession]
}

func (h *sessionHub) current() *activeSession {
	return h.cur.Load()
}

func (h *sessionHub) infoFor(s *activeSession) ui.SessionInfoResponse {
	return ui.SessionInfoResponse{
		ProjectName:  s.projectName,
		DBPath:       s.dbPath,
		Projects:     discoverProjects(h.cfg.DataDir),
		ProxyAddr:    h.proxyAddr,
		CASPKIHash:   h.spkiPin,
		AuthRequired: strings.TrimSpace(h.cfg.AuthToken) != "",
	}
}

func (h *sessionHub) openSession(runCtx context.Context, project string) (*activeSession, ui.RoundTripID, error) {
	sessCtx, sessCancel := context.WithCancel(runCtx)
	projectName, dbPath := resolveProjectDB(h.cfg.DataDir, project)
	db, err := history.OpenDB(sessCtx, dbPath)
	if err != nil {
		sessCancel()
		return nil, 0, fmt.Errorf("open project db %q: %w", projectName, err)
	}

	cleanup := func() {
		sessCancel()
		_ = db.Close()
	}

	sm, err := scope.NewManager(sessCtx, db)
	if err != nil {
		cleanup()
		return nil, 0, fmt.Errorf("create scope manager: %w", err)
	}
	ie := intercept.NewEngine(sm.InScope)
	rw, err := rewrite.NewEngine(sessCtx, db)
	if err != nil {
		ie.Stop()
		cleanup()
		return nil, 0, fmt.Errorf("create rewrite engine: %w", err)
	}
	rec, err := history.NewRecorder(sessCtx, db)
	if err != nil {
		ie.Stop()
		cleanup()
		return nil, 0, fmt.Errorf("create history recorder: %w", err)
	}
	rec.SetScope(sm.InScope, sm.RecordInScopeOnly)
	rec.SetSkipStaticAssets(sm.SkipStaticAssets)

	lastID, err := rec.LastID(sessCtx)
	if err != nil {
		rec.Stop()
		ie.Stop()
		cleanup()
		return nil, 0, fmt.Errorf("get last history ID: %w", err)
	}

	allocID := func() ui.RoundTripID {
		return h.p.NewRoundTrip().ID
	}

	rep, err := repeater.NewService(sessCtx, db, rec, allocID)
	if err != nil {
		rec.Stop()
		ie.Stop()
		cleanup()
		return nil, 0, fmt.Errorf("create repeater service: %w", err)
	}
	rep.SetBlockedAuthorities(h.uiAddr)
	col, err := collab.NewService(sessCtx, db)
	if err != nil {
		rec.Stop()
		ie.Stop()
		cleanup()
		return nil, 0, fmt.Errorf("create collab service: %w", err)
	}
	wsr, err := ws.NewRecorder(sessCtx, db)
	if err != nil {
		col.Stop()
		rec.Stop()
		ie.Stop()
		cleanup()
		return nil, 0, fmt.Errorf("create ws recorder: %w", err)
	}

	fz := fuzzer.NewService(sm)
	fz.SetBlockedAuthorities(h.uiAddr, h.proxyAddr)
	ag := agent.NewService(rec, sm, ie, allocID)
	ag.SetBlockedAuthorities(h.uiAddr, h.proxyAddr)
	mcpSrv := mcp.NewServer(rec, sm, rep, col, ag)
	mcpSrv.SetFuzzer(fz)
	mcpSrv.SetRewrite(rw)

	sess := &activeSession{
		projectName: projectName,
		dbPath:      dbPath,
		cancel:      sessCancel,
		db:          db,
		rec:         rec,
		sm:          sm,
		ie:          ie,
		rw:          rw,
		rep:         rep,
		col:         col,
		wsr:         wsr,
		fz:          fz,
		ag:          ag,
		mcp:         mcpSrv,
		apiMux:      http.NewServeMux(),
	}

	// Build middleware chain for this session (history outermost -> rewrite -> intercept -> CA download).
	ieReq, ieResp := ie.MiddleWare()
	rwReq, rwResp := rw.MiddleWare()
	recReq, recResp := rec.MiddleWare()
	caReq := caDownloadMiddleware(h.certPEM)

	baseReq := func(_ *proxy.RoundTrip, _ *http.Request) *http.Response { return nil }
	baseResp := func(_ *proxy.RoundTrip, _ *http.Response) {}
	sess.reqMW = recReq(rwReq(ieReq(caReq(baseReq))))
	sess.respMW = recResp(rwResp(ieResp(baseResp)))

	api.Setup(sessCtx, sess.apiMux, api.Services{
		History:   rec,
		Scope:     sm,
		Intercept: ie,
		Repeater:  rep,
		Rewrite:   rw,
		Fuzzer:    fz,
		Collab:    col,
		WS:        wsr,
		Agent:     ag,
		MCP:       mcpSrv,
		Session: func() ui.SessionInfoResponse {
			return h.infoFor(sess)
		},
		SwitchSession: func(_ context.Context, target string) (ui.SessionInfoResponse, error) {
			return h.switchProject(runCtx, target)
		},
		CACertPEM: h.certPEM,
	})
	return sess, lastID, nil
}

func (h *sessionHub) switchProject(runCtx context.Context, project string) (ui.SessionInfoResponse, error) {
	h.switchMu.Lock()
	defer h.switchMu.Unlock()

	targetName, _ := resolveProjectDB(h.cfg.DataDir, project)
	if cur := h.cur.Load(); cur != nil && cur.projectName == targetName {
		return h.infoFor(cur), nil
	}

	next, lastID, err := h.openSession(runCtx, targetName)
	if err != nil {
		return ui.SessionInfoResponse{}, err
	}
	h.p.ResetLastID(lastID)
	old := h.cur.Swap(next)
	if old != nil {
		old.close()
	}
	l.Infof("Switched active project to %q (%s)", next.projectName, next.dbPath)
	return h.infoFor(next), nil
}

// Run runs the Wapty MITM proxy and Web UI/API server until ctx is canceled or a server fails.
func Run(ctx context.Context, cfg Config) error {
	cfg = cfg.withDefaults()

	cert, key, err := loadOrCreateCA(cfg.DataDir)
	if err != nil {
		return err
	}
	ca, err := proxy.ParseCA(cert, key)
	if err != nil {
		return fmt.Errorf("parse CA: %w", err)
	}
	spkiPin, _ := proxy.CertSPKIPinPEM(cert)
	l.Infof("Certificates available in %s", cfg.DataDir)

	var lc net.ListenConfig
	proxyLn, err := lc.Listen(ctx, "tcp", cfg.ProxyAddr)
	if err != nil {
		return fmt.Errorf("listen proxy %q: %w", cfg.ProxyAddr, err)
	}
	uiLn, err := lc.Listen(ctx, "tcp", cfg.UIAddr)
	if err != nil {
		_ = proxyLn.Close()
		return fmt.Errorf("listen UI %q: %w", cfg.UIAddr, err)
	}

	p, err := proxy.New(ca, "wapty:default")
	if err != nil {
		_ = proxyLn.Close()
		_ = uiLn.Close()
		return fmt.Errorf("create proxy: %w", err)
	}
	p.SetProxyAuth(cfg.ProxyAuth)
	p.SetBlockedTargets(uiLn.Addr().String())
	p.SetVerifyUpstreamTLS(cfg.VerifyUpstreamTLS)

	if trimmedTok := strings.TrimSpace(cfg.AuthToken); trimmedTok != "" && len(trimmedTok) < 16 {
		l.Warnf("SECURITY WARNING: -auth-token is shorter than 16 characters; use a high-entropy token!")
	}
	if !ui.IsLoopbackHost(cfg.UIAddr) && strings.TrimSpace(cfg.AuthToken) == "" {
		l.Warnf("SECURITY WARNING: UI server bound to non-loopback address %q without -auth-token / WAPTY_AUTH_TOKEN!", cfg.UIAddr)
	}
	if !ui.IsLoopbackHost(cfg.ProxyAddr) && strings.TrimSpace(cfg.ProxyAuth) == "" {
		l.Warnf("SECURITY WARNING: MITM proxy bound to non-loopback address %q without -proxy-auth / WAPTY_PROXY_AUTH!", cfg.ProxyAddr)
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	hub := &sessionHub{
		cfg:       cfg,
		certPEM:   cert,
		spkiPin:   spkiPin,
		proxyAddr: proxyLn.Addr().String(),
		uiAddr:    uiLn.Addr().String(),
		p:         p,
	}

	initial, lastID, err := hub.openSession(runCtx, cfg.ProjectName)
	if err != nil {
		_ = proxyLn.Close()
		_ = uiLn.Close()
		return err
	}
	hub.cur.Store(initial)
	defer func() {
		if cur := hub.cur.Swap(nil); cur != nil {
			cur.close()
		}
	}()

	p.SetLastID(lastID)
	p.Intercept(
		func(_ proxy.RequestInterceptor) proxy.RequestInterceptor {
			return func(rt *proxy.RoundTrip, req *http.Request) *http.Response {
				if cur := hub.current(); cur != nil {
					return cur.reqMW(rt, req)
				}
				return nil
			}
		},
		func(_ proxy.ResponseInterceptor) proxy.ResponseInterceptor {
			return func(rt *proxy.RoundTrip, resp *http.Response) {
				if cur := hub.current(); cur != nil {
					cur.respMW(rt, resp)
				}
			}
		},
	)
	p.SetWSObserver(func(wsCtx context.Context, streamID, host, path string, c2s, s2c io.Reader) {
		if cur := hub.current(); cur != nil {
			if cur.sm != nil && cur.sm.RecordInScopeOnly() && !cur.sm.InScope("ws", host, path) {
				var drainWG sync.WaitGroup
				drainWG.Go(func() { _, _ = io.Copy(io.Discard, c2s) })
				drainWG.Go(func() { _, _ = io.Copy(io.Discard, s2c) })
				drainWG.Wait()
				return
			}
			cur.wsr.ObserveStream(wsCtx, streamID, host, path, c2s, s2c)
		}
	})

	rootHandler := buildUIHandler(cfg, uiLn.Addr().String(), hub)

	proxySrv := &http.Server{
		Handler:           p.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		BaseContext:       func(net.Listener) context.Context { return runCtx },
	}
	uiSrv := &http.Server{
		Handler:           rootHandler,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		BaseContext:       func(net.Listener) context.Context { return runCtx },
	}

	l.Infof("Proxy listening on http://%s", proxyLn.Addr().String())
	l.Infof("UI listening on http://%s", uiLn.Addr().String())
	l.Infof("MCP Streamable HTTP endpoint at http://%s%s", uiLn.Addr().String(), ui.MCPPath)
	l.Infof("CA certificate available at http://%s%s (or http://%s%s via proxy)",
		uiLn.Addr().String(), ui.CACertPath, magicProxyHost, ui.CACertPath)

	return serveUntilCanceled(runCtx, cancel, proxySrv, proxyLn, uiSrv, uiLn)
}

func buildUIHandler(cfg Config, uiAddr string, hub *sessionHub) http.Handler {
	var extraHosts []string
	for part := range strings.SplitSeq(cfg.AllowedHosts, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			extraHosts = append(extraHosts, trimmed)
		}
	}
	staticHandler := ui.StaticHandler(cfg.DevUIDir)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasPrefix(path, ui.APIPath+"/") || path == ui.APIPath || path == ui.MCPPath || path == ui.CACertPath {
			cur := hub.current()
			if cur == nil {
				http.Error(w, "wapty session unavailable", http.StatusServiceUnavailable)
				return
			}
			if r.Body != nil && path != ui.CACertPath {
				r.Body = http.MaxBytesReader(w, r.Body, maxAPIBodyBytes)
			}
			cur.apiMux.ServeHTTP(w, r)
			return
		}
		staticHandler.ServeHTTP(w, r)
	})
	return ui.HostGuard(uiAddr, extraHosts, ui.SecurityHeaders(api.WithAuth(cfg.AuthToken, inner)))
}

func loadOrCreateCA(dir string) (cert, key []byte, err error) {
	cert, key, err = proxy.LoadCA(dir)
	if err == nil {
		return cert, key, nil
	}
	cert, key, err = proxy.GenerateCA()
	if err != nil {
		return nil, nil, fmt.Errorf("generate CA: %w", err)
	}
	if err := proxy.StoreCA(dir, cert, key); err != nil {
		return nil, nil, fmt.Errorf("store CA: %w", err)
	}
	l.Infof("Certificates generated")
	return cert, key, nil
}

func caDownloadMiddleware(caCertPEM []byte) proxy.RequestInterceptorMiddleWare {
	return func(next proxy.RequestInterceptor) proxy.RequestInterceptor {
		return func(rt *proxy.RoundTrip, req *http.Request) *http.Response {
			if req.Method == http.MethodGet && req.Host == magicProxyHost && req.URL.Path == ui.CACertPath {
				h := make(http.Header)
				h.Set("Content-Type", "application/x-x509-ca-cert")
				h.Set("Content-Disposition", `attachment; filename="wapty-ca.crt"`)
				return &http.Response{
					StatusCode:    http.StatusOK,
					Status:        http.StatusText(http.StatusOK),
					Proto:         "HTTP/1.1",
					ProtoMajor:    1,
					ProtoMinor:    1,
					Header:        h,
					Body:          io.NopCloser(bytes.NewReader(caCertPEM)),
					ContentLength: int64(len(caCertPEM)),
					Request:       req,
				}
			}
			return next(rt, req)
		}
	}
}

func serveUntilCanceled(runCtx context.Context, cancel context.CancelFunc, proxySrv *http.Server, proxyLn net.Listener, uiSrv *http.Server, uiLn net.Listener) error {
	errCh := make(chan error, 2)
	var wg sync.WaitGroup
	start := func(name string, srv *http.Server, ln net.Listener) {
		wg.Go(func() {
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("%s server: %w", name, err)
				cancel()
			}
		})
	}
	start("proxy", proxySrv, proxyLn)
	start("ui", uiSrv, uiLn)

	<-runCtx.Done()

	shutCtx, shutCancel := context.WithTimeout(context.WithoutCancel(runCtx), shutdownTimeout)
	defer shutCancel()
	_ = proxySrv.Shutdown(shutCtx)
	_ = uiSrv.Shutdown(shutCtx)
	wg.Wait()

	select {
	case err := <-errCh:
		return err
	default:
		return nil
	}
}
