package proxy_test

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/testing/proxytesting"
)

func TestGenerateCAHardenedConstraints(t *testing.T) {
	a := tst.Go(t)

	certPEM, _ := a.Do2(proxy.GenerateCA())
	block, _ := pem.Decode(certPEM)
	a.Be(block != nil)
	cert := a.Do(x509.ParseCertificate(block.Bytes))

	a.Is(true, cert.IsCA)
	a.Is(true, cert.BasicConstraintsValid)
	a.Is(0, cert.MaxPathLen)
	a.Is(true, cert.MaxPathLenZero)
	a.Is(true, len(cert.SubjectKeyId) > 0)
}

func TestProxyStripsProxyAuthAndBlocksURLHostControlPlane(t *testing.T) {
	a := tst.Go(t)

	var seenProxyAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenProxyAuth = r.Header.Get("Proxy-Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(upstream.Close)

	controlPlane := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("secret-control-plane"))
	}))
	t.Cleanup(controlPlane.Close)

	ca, caPool := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:sec"))
	p.SetProxyAuth("alice:s3cr3t")

	cpURL := a.Do(url.Parse(controlPlane.URL))
	p.SetBlockedTargets(cpURL.Host)

	proxySrv := httptest.NewServer(p.Handler())
	t.Cleanup(proxySrv.Close)
	proxyURL := a.Do(url.Parse(proxySrv.URL))

	// Without Proxy-Authorization, proxy returns 407.
	unauthClient := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}}
	r407 := a.Do(unauthClient.Get(upstream.URL + "/ping"))
	_ = r407.Body.Close()
	a.Is(http.StatusProxyAuthRequired, r407.StatusCode)

	// With valid Proxy-Authorization, proxy allows HTTP request and strips credential before upstream.
	creds := base64.StdEncoding.EncodeToString([]byte("alice:s3cr3t"))
	req := a.Do(http.NewRequestWithContext(t.Context(), http.MethodGet, upstream.URL+"/ping", nil))
	req.Header.Set("Proxy-Authorization", "Basic "+creds)
	rOK := a.Do(unauthClient.Do(req))
	_ = rOK.Body.Close()
	a.Is(http.StatusOK, rOK.StatusCode)
	a.Is("", seenProxyAuth)

	// HTTPS CONNECT with valid Proxy-Authorization succeeds through MITM and strips credentials.
	var seenHTTPSProxyAuth string
	httpsUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenHTTPSProxyAuth = r.Header.Get("Proxy-Authorization")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("https-ok"))
	}))
	t.Cleanup(httpsUpstream.Close)

	authProxyURL := a.Do(url.Parse(proxySrv.URL))
	authProxyURL.User = url.UserPassword("alice", "s3cr3t")
	httpsClient := &http.Client{
		Transport: &http.Transport{
			Proxy:           http.ProxyURL(authProxyURL),
			TLSClientConfig: &tls.Config{RootCAs: caPool, MinVersion: tls.VersionTLS12},
		},
	}
	rHTTPS := a.Do(httpsClient.Get(httpsUpstream.URL + "/secure"))
	_ = rHTTPS.Body.Close()
	a.Is(http.StatusOK, rHTTPS.StatusCode)
	a.Is("", seenHTTPSProxyAuth)

	// Raw wire-level request with spoofed Host header cannot bypass blocked control-plane target in Request-URI.
	conn := a.Do(net.Dial("tcp", proxySrv.Listener.Addr().String()))
	defer func() { _ = conn.Close() }()
	rawWireReq := fmt.Sprintf(
		"GET %s/api/session HTTP/1.1\r\nHost: innocent.example.com\r\nProxy-Authorization: Basic %s\r\nConnection: close\r\n\r\n",
		controlPlane.URL,
		creds,
	)
	_ = a.Do(conn.Write([]byte(rawWireReq)))
	rBlocked := a.Do(http.ReadResponse(bufio.NewReader(conn), nil))
	_ = rBlocked.Body.Close()
	a.Is(http.StatusForbidden, rBlocked.StatusCode)
}
