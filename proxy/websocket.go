package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// WSObserver receives teed client->server and server->client WebSocket frame streams.
type WSObserver func(ctx context.Context, streamID, host, path string, clientToServer, serverToClient io.Reader)

func isWebSocketUpgrade(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return false
	}
	for part := range strings.SplitSeq(r.Header.Get("Connection"), ",") {
		if strings.EqualFold(strings.TrimSpace(part), "upgrade") {
			return true
		}
	}
	return false
}

func (p *Proxy) handleWebSocketProxy(w http.ResponseWriter, r *http.Request) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "websocket hijack unsupported", http.StatusInternalServerError)
		return
	}

	targetAddr := r.Host
	if targetAddr == "" {
		targetAddr = r.URL.Host
	}
	useTLS := strings.EqualFold(r.URL.Scheme, "https") || strings.EqualFold(r.URL.Scheme, "wss")
	if !strings.Contains(targetAddr, ":") {
		if useTLS {
			targetAddr += ":443"
		} else {
			targetAddr += ":80"
		}
	}
	if p.isBlockedTarget(targetAddr) {
		http.Error(w, "forbidden: proxying WebSocket to Wapty's own control plane is blocked", http.StatusForbidden)
		return
	}

	var d net.Dialer
	d.Timeout = 10 * time.Second //nolint:mnd // Standard upstream dial timeout.
	var (
		upConn net.Conn
		err    error
	)
	if useTLS {
		serverName, _ := splitHostPortProxy(targetAddr)
		tlsDialer := &tls.Dialer{
			NetDialer: &d,
			Config: &tls.Config{
				ServerName:         serverName,
				InsecureSkipVerify: true, //nolint:gosec // Pentesting proxy supports self-signed targets.
			},
		}
		upConn, err = tlsDialer.DialContext(r.Context(), "tcp", targetAddr)
	} else {
		upConn, err = d.DialContext(r.Context(), "tcp", targetAddr)
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("dial websocket upstream %s: %v", targetAddr, err), http.StatusBadGateway)
		return
	}
	defer func() { _ = upConn.Close() }()

	// Rewrite absolute proxy URL into origin-form request for upstream server.
	outReq := r.Clone(r.Context())
	outReq.RequestURI = ""
	outReq.URL.Scheme = ""
	outReq.URL.Host = ""
	if outReq.URL.Path == "" {
		outReq.URL.Path = "/"
	}
	if err := outReq.Write(upConn); err != nil {
		http.Error(w, fmt.Sprintf("write websocket upgrade: %v", err), http.StatusBadGateway)
		return
	}

	upReader := bufio.NewReader(upConn)
	resp, err := http.ReadResponse(upReader, outReq)
	if err != nil {
		http.Error(w, fmt.Sprintf("read websocket upgrade response: %v", err), http.StatusBadGateway)
		return
	}

	clientConn, clientRW, err := hj.Hijack()
	if err != nil {
		_ = resp.Body.Close()
		return
	}
	defer func() { _ = clientConn.Close() }()

	if err := resp.Write(clientRW); err != nil {
		_ = resp.Body.Close()
		return
	}
	if err := clientRW.Flush(); err != nil {
		_ = resp.Body.Close()
		return
	}
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusSwitchingProtocols {
		return
	}

	c2sPipeR, c2sPipeW := io.Pipe()
	s2cPipeR, s2cPipeW := io.Pipe()

	streamID := fmt.Sprintf("ws-%d", p.NewRoundTrip().ID)
	obs := p.wsObserver
	var obsWG sync.WaitGroup
	if obs != nil {
		obsCtx := context.WithoutCancel(r.Context())
		obsWG.Go(func() {
			obs(obsCtx, streamID, r.Host, r.URL.RequestURI(), c2sPipeR, s2cPipeR)
		})
	} else {
		_ = c2sPipeR.Close()
		_ = s2cPipeR.Close()
	}

	var relayWG sync.WaitGroup
	relayWG.Go(func() {
		defer func() { _ = c2sPipeW.Close() }()
		var dst io.Writer = upConn
		if obs != nil {
			dst = io.MultiWriter(upConn, nonBlockingPipeWriter{w: c2sPipeW})
		}
		_, _ = io.Copy(dst, clientRW)
		if tc, ok := upConn.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	})
	relayWG.Go(func() {
		defer func() { _ = s2cPipeW.Close() }()
		var dst io.Writer = clientConn
		if obs != nil {
			dst = io.MultiWriter(clientConn, nonBlockingPipeWriter{w: s2cPipeW})
		}
		_, _ = io.Copy(dst, upReader)
		if tc, ok := clientConn.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	})

	relayWG.Wait()
	obsWG.Wait()
}

type nonBlockingPipeWriter struct {
	w *io.PipeWriter
}

func (n nonBlockingPipeWriter) Write(p []byte) (int, error) {
	_, _ = n.w.Write(p)
	return len(p), nil
}
