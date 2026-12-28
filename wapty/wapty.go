// Package wapty implements a simple Web Application Penetration Testing suite.
package wapty

import (
	"bytes"
	"context"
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
)

const (
	// DefaultProxyAddr is the default listen address for the MITM proxy.
	DefaultProxyAddr = "127.0.0.1:8989"
	// DefaultUIAddr is the default listen address for the Web UI and API server.
	DefaultUIAddr = "127.0.0.1:8080"

	magicProxyHost    = "wapty"
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 5 * time.Second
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
}

const defaultProjectName = "default"

func resolveProjectDB(dataDir, project string) (projectName, dbPath string) {
	p := strings.TrimSpace(project)
	if p == "" || p == defaultProjectName || p == "history" {
		return defaultProjectName, filepath.Join(dataDir, "history.db")
	}
	clean := filepath.Base(p)
	clean = strings.TrimSuffix(clean, ".wapty.db")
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
	l.Infof("Certificates available in %s", cfg.DataDir)

	p, err := proxy.New(ca, "wapty:default")
	if err != nil {
		return fmt.Errorf("create proxy: %w", err)
	}

	projectName, dbPath := resolveProjectDB(cfg.DataDir, cfg.ProjectName)
	db, err := history.OpenDB(ctx, dbPath)
	if err != nil {
		return fmt.Errorf("open history db: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			l.Errorf("Close history db: %v", err)
		}
	}()

	sm, err := scope.NewManager(ctx, db)
	if err != nil {
		return fmt.Errorf("create scope manager: %w", err)
	}
	ie := intercept.NewEngine(sm.InScope)
	defer ie.Stop()

	rw, err := rewrite.NewEngine(ctx, db)
	if err != nil {
		return fmt.Errorf("create rewrite engine: %w", err)
	}

	r, err := history.NewRecorder(ctx, db)
	if err != nil {
		return fmt.Errorf("create history recorder: %w", err)
	}
	defer r.Stop()
	r.SetScope(sm.InScope, sm.RecordInScopeOnly)

	lastID, err := r.LastID(ctx)
	if err != nil {
		return fmt.Errorf("get last history ID: %w", err)
	}
	p.SetLastID(lastID)
	p.Intercept(caDownloadMiddleware(cert), nil)
	p.Intercept(ie.MiddleWare())
	p.Intercept(rw.MiddleWare())
	p.Intercept(r.MiddleWare())

	allocID := func() ui.RoundTripID {
		return p.NewRoundTrip().ID
	}

	rep, err := repeater.NewService(ctx, db, r, allocID)
	if err != nil {
		return fmt.Errorf("create repeater service: %w", err)
	}

	col, err := collab.NewService(ctx, db)
	if err != nil {
		return fmt.Errorf("create collab service: %w", err)
	}
	defer col.Stop()

	fz := fuzzer.NewService(sm)
	ag := agent.NewService(r, sm, ie, allocID)
	mcpSrv := mcp.NewServer(r, sm, rep, col, ag)
	mcpSrv.SetFuzzer(fz)

	uiMux := http.NewServeMux()
	api.Setup(ctx, uiMux, api.Services{
		History:   r,
		Scope:     sm,
		Intercept: ie,
		Repeater:  rep,
		Rewrite:   rw,
		Fuzzer:    fz,
		Collab:    col,
		Agent:     ag,
		MCP:       mcpSrv,
		Session: func() ui.SessionInfoResponse {
			return ui.SessionInfoResponse{
				ProjectName: projectName,
				DBPath:      dbPath,
				Projects:    discoverProjects(cfg.DataDir),
			}
		},
		CACertPEM: cert,
	})
	uiMux.Handle("/", ui.StaticHandler(cfg.DevUIDir))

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

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	proxySrv := &http.Server{
		Handler:           p.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		BaseContext:       func(net.Listener) context.Context { return runCtx },
	}
	uiSrv := &http.Server{
		Handler:           uiMux,
		ReadHeaderTimeout: readHeaderTimeout,
		BaseContext:       func(net.Listener) context.Context { return runCtx },
	}

	l.Infof("Proxy listening on http://%s", proxyLn.Addr().String())
	l.Infof("UI listening on http://%s", uiLn.Addr().String())
	l.Infof("MCP Streamable HTTP endpoint at http://%s%s", uiLn.Addr().String(), ui.MCPPath)
	l.Infof("CA certificate available at http://%s%s (or http://%s%s via proxy)",
		uiLn.Addr().String(), ui.CACertPath, magicProxyHost, ui.CACertPath)

	return serveUntilCanceled(runCtx, cancel, proxySrv, proxyLn, uiSrv, uiLn)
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
