package ws_test

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/history"
	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/testing/proxytesting"
	"github.com/empijei/web-proxy/ui"
	"github.com/empijei/web-proxy/ws"
)

func buildWSFrame(opcode byte, masked bool, payload []byte) []byte {
	var buf bytes.Buffer
	buf.WriteByte(0x80 | opcode)
	b1 := byte(len(payload))
	if masked {
		b1 |= 0x80
	}
	buf.WriteByte(b1)
	if masked {
		mask := [4]byte{0x12, 0x34, 0x56, 0x78}
		buf.Write(mask[:])
		for i, c := range payload {
			buf.WriteByte(c ^ mask[i%4])
		}
	} else {
		buf.Write(payload)
	}
	return buf.Bytes()
}

func TestWSFrameParserAndProxyCapture(t *testing.T) {
	a := tst.Go(t)
	ctx := t.Context()

	// 1. Unit test masked + unmasked frame decoding.
	var wire bytes.Buffer
	wire.Write(buildWSFrame(0x1, true, []byte("hello from client")))
	wire.Write(buildWSFrame(0x2, false, []byte{0xDE, 0xAD, 0xBE, 0xEF}))
	var parsed []ws.Frame
	ws.ReadFrames(&wire, func(f ws.Frame) {
		parsed = append(parsed, f)
	})
	a.Is(2, len(parsed))
	a.Is("text", parsed[0].Opcode)
	a.Is("hello from client", string(parsed[0].Payload))
	a.Is("binary", parsed[1].Opcode)
	a.Is(true, parsed[1].IsBinary)

	// 2. End-to-end ws:// proxy capture into SQLite + API list/SSE.
	db := a.Do(history.OpenDB(ctx, ":memory:"))
	t.Cleanup(func() { _ = db.Close() })
	rec := a.Do(ws.NewRecorder(ctx, db))
	t.Cleanup(rec.Stop)

	// Minimal RFC 6455 echo server.
	wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "no hijack", http.StatusInternalServerError)
			return
		}
		conn, rw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		_ = rw.Flush()
		ws.ReadFrames(rw, func(f ws.Frame) {
			if f.Opcode == "text" {
				_, _ = rw.Write(buildWSFrame(0x1, false, []byte("echo:"+string(f.Payload))))
				_ = rw.Flush()
			}
		})
	}))
	t.Cleanup(wsServer.Close)
	wsHost := strings.TrimPrefix(wsServer.URL, "http://")

	ca, _ := proxytesting.SetupCert(t)
	p := a.Do(proxy.New(ca, "test:ws"))
	p.SetWSObserver(rec.ObserveStream)
	proxySrv := httptest.NewServer(p.Handler())
	t.Cleanup(proxySrv.Close)
	proxyAddr := strings.TrimPrefix(proxySrv.URL, "http://")

	// Dial the proxy directly and send an HTTP Upgrade: websocket request.
	conn := a.Do(net.DialTimeout("tcp", proxyAddr, 3*time.Second))
	defer func() { _ = conn.Close() }()
	_, err := conn.Write([]byte("GET http://" + wsHost + "/chat HTTP/1.1\r\nHost: " + wsHost + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n"))
	a.No(err)

	br := bufio.NewReader(conn)
	resp := a.Do(http.ReadResponse(br, nil))
	_ = resp.Body.Close()
	a.Is(http.StatusSwitchingProtocols, resp.StatusCode)

	// Send one masked client text frame and read back the server echo frame.
	_, err = conn.Write(buildWSFrame(0x1, true, []byte("ping-wapty")))
	a.No(err)
	var echoGot []byte
	var hdr [2]byte
	_, err = br.Read(hdr[:])
	a.No(err)
	echoLen := int(hdr[1] & 0x7F)
	echoGot = make([]byte, echoLen)
	_, err = br.Read(echoGot)
	a.No(err)
	a.Is("echo:ping-wapty", string(echoGot))
	_ = conn.Close()

	// Wait briefly for observer goroutine to commit both frames to SQLite.
	deadline := time.Now().Add(3 * time.Second)
	var msgs []ui.WSMessage
	for time.Now().Before(deadline) {
		msgs = a.Do(rec.List(ctx, ui.WSListRequest{}))
		if len(msgs) >= 2 {
			break
		}
		time.Sleep(15 * time.Millisecond) //nolint:forbidigo // Short polling wait for async WS capture.
	}
	a.Is(true, len(msgs) >= 2)

	mux := http.NewServeMux()
	rec.RegisterAPI(mux)
	apiSrv := httptest.NewServer(mux)
	t.Cleanup(apiSrv.Close)
	listRPC := ui.WSListEP.RemoteWithOrigin(apiSrv.URL)
	listed := a.Do(listRPC(ctx, ui.WSListRequest{Host: wsHost}))
	a.Is(true, len(listed.Messages) >= 2)
	_ = binary.BigEndian
}
