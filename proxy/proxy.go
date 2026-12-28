// Package proxy implements a mitm https proxy with support for pluggable intercept logic.
package proxy

import (
	"bytes"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/elazarl/goproxy"
	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/netguard"
	"github.com/empijei/web-proxy/ui"
)

// Proxy is a machine-in-the-middle proxy.
type Proxy struct {
	name string
	gp   *goproxy.ProxyHttpServer

	ids      atomic.Uint64
	started  atomic.Bool
	reqMitm  RequestInterceptor
	respMitm ResponseInterceptor

	policyMu          sync.RWMutex
	wsObserver        WSObserver
	proxyAuthCred     []byte // "user:pass" when Proxy-Authorization Basic is required
	verifyUpstreamTLS bool
	blocker           netguard.Blocker
}

// New returns a new proxy using ca as Certificate Authority.
func New(ca *tls.Certificate, name string) (*Proxy, error) {
	p := &Proxy{
		name: name,
		gp:   goproxy.NewProxyHttpServer(),

		// The base intercptors do nothing.
		reqMitm:  func(_ *RoundTrip, _ *http.Request) *http.Response { return nil },
		respMitm: func(_ *RoundTrip, _ *http.Response) {},
	}

	p.gp.Tr = &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, //nolint:gosec // Pentesting MITM proxy defaults to supporting self-signed targets; overridable via SetVerifyUpstreamTLS.
		},
		Proxy:       http.ProxyFromEnvironment,
		DialContext: p.blocker.DialContext(&net.Dialer{}),
	}

	customCaMitm := &goproxy.ConnectAction{Action: goproxy.ConnectMitm, TLSConfig: goproxy.TLSConfigFromCA(ca)}
	p.gp.OnRequest().HandleConnect(
		goproxy.FuncHttpsHandler(func(host string, gctx *goproxy.ProxyCtx) (*goproxy.ConnectAction, string) {
			if gctx != nil && gctx.Req != nil && !p.checkProxyAuth(gctx.Req) {
				return goproxy.RejectConnect, host
			}
			if p.blocker.IsBlockedAuthority("https", host) {
				return goproxy.RejectConnect, host
			}
			return customCaMitm, host
		}))

	p.gp.OnRequest().DoFunc(p.onReq)
	p.gp.OnResponse().DoFunc(p.onResp)
	return p, nil
}

// SetVerifyUpstreamTLS controls whether upstream HTTPS/WSS server certificates are verified.
func (p *Proxy) SetVerifyUpstreamTLS(verify bool) {
	p.policyMu.Lock()
	p.verifyUpstreamTLS = verify
	if p.gp != nil && p.gp.Tr != nil {
		p.gp.Tr.TLSClientConfig = &tls.Config{
			InsecureSkipVerify: !verify, //nolint:gosec // Configurable via -verify-upstream-tls.
		}
	}
	p.policyMu.Unlock()
}

func (p *Proxy) shouldVerifyUpstreamTLS() bool {
	p.policyMu.RLock()
	v := p.verifyUpstreamTLS
	p.policyMu.RUnlock()
	return v
}

// SetProxyAuth configures optional HTTP Basic Proxy-Authorization ("user:pass").
func (p *Proxy) SetProxyAuth(userPass string) {
	trimmed := strings.TrimSpace(userPass)
	p.policyMu.Lock()
	if trimmed == "" {
		p.proxyAuthCred = nil
	} else {
		p.proxyAuthCred = []byte(trimmed)
	}
	p.policyMu.Unlock()
}

// SetBlockedTargets configures host:port targets (such as Wapty's own UI server)
// that clients are not permitted to proxy to (enforced at both pre-check and dial-time IP resolution).
func (p *Proxy) SetBlockedTargets(addrs ...string) {
	p.blocker.Set(addrs...)
}

func (p *Proxy) checkProxyAuth(r *http.Request) bool {
	p.policyMu.RLock()
	want := p.proxyAuthCred
	p.policyMu.RUnlock()
	if len(want) == 0 {
		return true
	}
	hdr := strings.TrimSpace(r.Header.Get("Proxy-Authorization"))
	encoded, ok := strings.CutPrefix(hdr, "Basic ")
	if !ok {
		encoded, ok = strings.CutPrefix(hdr, "basic ")
	}
	if !ok {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(decoded, want) == 1
}

func splitHostPortProxy(addr string) (host, port string) {
	trimmed := strings.TrimSpace(addr)
	if h, p, err := net.SplitHostPort(trimmed); err == nil {
		return strings.Trim(h, "[]"), p
	}
	return strings.Trim(trimmed, "[]"), ""
}

// SetLastID sets the starting ID counter for new roundtrips so IDs continue
// monotonically after previously persisted roundtrips.
//
// SetLastID MUST be called before starting the proxy.
func (p *Proxy) SetLastID(id ui.RoundTripID) {
	if p.started.Load() {
		panic("cannot call SetLastID after the proxy.Handler has been created")
	}
	p.ids.Store(uint64(id))
}

// ResetLastID updates the monotonic roundtrip ID counter at runtime (e.g. when switching project DBs).
func (p *Proxy) ResetLastID(id ui.RoundTripID) {
	p.ids.Store(uint64(id))
}

// SetWSObserver attaches an observer invoked for proxied WebSocket streams.
func (p *Proxy) SetWSObserver(obs WSObserver) {
	p.policyMu.Lock()
	p.wsObserver = obs
	p.policyMu.Unlock()
}

func (p *Proxy) getWSObserver() WSObserver {
	p.policyMu.RLock()
	obs := p.wsObserver
	p.policyMu.RUnlock()
	return obs
}

// Intercept allows to setup additional request or response interception logic.
//
// Intercept MUST be called before starting the proxy.
func (p *Proxy) Intercept(req RequestInterceptorMiddleWare, resp ResponseInterceptorMiddleWare) {
	if p.started.Load() {
		panic("cannot call Intercept after the proxy.Handler has been created")
	}
	if req != nil {
		p.reqMitm = req(p.reqMitm)
	}
	if resp != nil {
		p.respMitm = resp(p.respMitm)
	}
}

// Handler returns the handler running the CONNECT and WebSocket proxy.
func (p *Proxy) Handler() http.Handler {
	p.started.Store(true)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !p.checkProxyAuth(r) {
			w.Header().Set("Proxy-Authenticate", `Basic realm="wapty"`)
			http.Error(w, "proxy authentication required", http.StatusProxyAuthRequired)
			return
		}
		// Strip hop-by-hop proxy credentials immediately so they are never forwarded
		// to upstream servers or persisted into SQLite history/exports.
		r.Header.Del("Proxy-Authorization")
		r.Header.Del("Proxy-Connection")

		scheme := "http"
		var urlHost string
		if r.URL != nil {
			if r.URL.Scheme != "" {
				scheme = r.URL.Scheme
			}
			urlHost = r.URL.Host
		}
		if r.Method == http.MethodConnect {
			scheme = "https"
		}
		if p.blocker.IsBlockedAuthority(scheme, urlHost) || p.blocker.IsBlockedAuthority(scheme, r.Host) {
			http.Error(w, "forbidden: proxying to Wapty's own control plane is blocked", http.StatusForbidden)
			return
		}

		if isWebSocketUpgrade(r) {
			p.handleWebSocketProxy(w, r)
			return
		}
		p.gp.ServeHTTP(w, r)
	})
}

func (p *Proxy) onReq(req *http.Request, gctx *goproxy.ProxyCtx) (*http.Request, *http.Response) {
	scheme := "http"
	var urlHost string
	if req.URL != nil {
		if req.URL.Scheme != "" {
			scheme = req.URL.Scheme
		}
		urlHost = req.URL.Host
	}
	if p.blocker.IsBlockedAuthority(scheme, urlHost) || p.blocker.IsBlockedAuthority(scheme, req.Host) {
		return nil, &http.Response{
			StatusCode: http.StatusForbidden,
			Status:     http.StatusText(http.StatusForbidden),
			Proto:      "HTTP/1.1",
			ProtoMajor: 1,
			ProtoMinor: 1,
			Header:     http.Header{"Content-Type": []string{"text/plain; charset=utf-8"}},
			Body:       io.NopCloser(bytes.NewBufferString("forbidden: proxying to Wapty's own control plane is blocked\n")),
			Request:    req,
		}
	}
	rt := p.NewRoundTrip()
	gctx.UserData = rt
	resp := p.reqMitm(rt, req)
	if resp != nil {
		rt.Skipped = true
		p.onResp(resp, gctx)
		return nil, resp
	}
	return req, nil
}

func (p *Proxy) onResp(resp *http.Response, gctx *goproxy.ProxyCtx) *http.Response {
	if resp == nil {
		return nil
	}
	rt, ok := gctx.UserData.(*RoundTrip)
	if !ok {
		if resp.Request != nil {
			l.Errorf("Got response without RoundTrip for '%s %s'", resp.Request.Method, resp.Request.URL.Path)
		}
		return resp
	}
	p.respMitm(rt, resp)
	return resp
}
