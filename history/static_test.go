package history_test

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/testing/proxytesting"
)

func TestIsNonSecurityAsset(t *testing.T) {
	cases := []struct {
		name        string
		method      string
		path        string
		contentType string
		status      int
		want        bool
	}{
		{name: "png image", method: "GET", path: "/img/logo.png", contentType: "image/png", status: 200, want: true},
		{name: "extensionless webp image", method: "GET", path: "/_next/image?url=a&w=640", contentType: "image/webp", status: 200, want: true},
		{name: "css stylesheet", method: "GET", path: "/assets/site.css?v=2", contentType: "text/css; charset=utf-8", status: 200, want: true},
		{name: "audio mp3", method: "GET", path: "/media/ep1.mp3", contentType: "audio/mpeg", status: 206, want: true},
		{name: "video mp4", method: "GET", path: "/media/clip.mp4", contentType: "video/mp4", status: 200, want: true},
		{name: "font woff2", method: "GET", path: "/fonts/inter.woff2", contentType: "font/woff2", status: 200, want: true},
		{name: "legacy font mime", method: "GET", path: "/fonts/old", contentType: "application/font-woff", status: 200, want: true},
		{name: "304 png without content-type", method: "GET", path: "/img/logo.png", contentType: "", status: 304, want: true},
		{name: "octet-stream ico", method: "HEAD", path: "/favicon.ico", contentType: "application/octet-stream", status: 200, want: true},
		{name: "css source map", method: "GET", path: "/app.css.map", contentType: "", status: 200, want: true},
		// Security-relevant traffic must NOT be skipped.
		{name: "javascript bundle", method: "GET", path: "/static/bundle.js", contentType: "application/javascript", status: 200, want: false},
		{name: "javascript module without ct", method: "GET", path: "/app.mjs", contentType: "", status: 200, want: false},
		{name: "html page", method: "GET", path: "/index.html", contentType: "text/html; charset=utf-8", status: 200, want: false},
		{name: "json api", method: "GET", path: "/api/users", contentType: "application/json", status: 200, want: false},
		{name: "post upload png", method: "POST", path: "/api/upload/avatar.png", contentType: "image/png", status: 201, want: false},
		{name: "options preflight", method: "OPTIONS", path: "/style.css", contentType: "", status: 204, want: false},
		{name: "500 error on png", method: "GET", path: "/img/logo.png", contentType: "image/png", status: 500, want: false},
		{name: "403 forbidden on css", method: "GET", path: "/admin.css", contentType: "text/css", status: 403, want: false},
		{name: "302 redirect on png", method: "GET", path: "/img/logo.png", contentType: "", status: 302, want: false},
		{name: "html error on missing png", method: "GET", path: "/img/missing.png", contentType: "text/html", status: 404, want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := history.IsNonSecurityAsset(tc.method, tc.path, tc.contentType, tc.status)
			if got != tc.want {
				t.Errorf("IsNonSecurityAsset(%q, %q, %q, %d) = %v, want %v",
					tc.method, tc.path, tc.contentType, tc.status, got, tc.want)
			}
		})
	}
}

func TestRecorderSkipsStaticAssetsByDefault(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()
	r := newTestRecorder(t)

	var skipStatic atomic.Bool
	skipStatic.Store(true)
	r.SetSkipStaticAssets(skipStatic.Load)

	ca, caPool := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:static"))
	p.Intercept(r.MiddleWare())

	h := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/logo.png":
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("png-bytes"))
		case "/theme.css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("body{color:red}"))
		case "/audio/intro.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("mp3-bytes"))
		case "/app.js":
			w.Header().Set("Content-Type", "application/javascript")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("console.log('keep');"))
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}
	})
	remote, cl := proxytesting.SetupProxyAndClient(t, caPool, p, h)

	// Static media/CSS requests are proxied normally to the client, but NOT stored in SQLite.
	for _, tc := range []struct {
		path string
		body string
	}{
		{"/logo.png", "png-bytes"},
		{"/theme.css", "body{color:red}"},
		{"/audio/intro.mp3", "mp3-bytes"},
	} {
		resp := a.Do(cl.Get(remote + tc.path))
		body := a.Do(io.ReadAll(resp.Body))
		_ = resp.Body.Close()
		a.Is(http.StatusOK, resp.StatusCode)
		a.Is(tc.body, string(body))
	}

	// JavaScript, JSON, and POST requests ARE stored.
	_ = a.Do(cl.Get(remote + "/app.js"))
	_ = a.Do(cl.Get(remote + "/api/items"))
	_ = a.Do(cl.Post(remote+"/logo.png", "image/png", strings.NewReader("upload")))

	got := a.Do(r.GetAll(ctx))
	a.Is(3, len(got))
	a.Is("/app.js", got[0].Metadata.PathAndQuery)
	a.Is("/api/items", got[1].Metadata.PathAndQuery)
	a.Is(http.MethodPost, got[2].Metadata.Method)

	// Disabling SkipStaticAssets stores images/CSS again.
	skipStatic.Store(false)
	_ = a.Do(cl.Get(remote + "/theme.css"))
	got = a.Do(r.GetAll(ctx))
	a.Is(4, len(got))
	a.Is("/theme.css", got[3].Metadata.PathAndQuery)
}
