package proxy_test

import (
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/proxy"
)

func TestCA(t *testing.T) {
	a := tst.Go(t)
	dir := t.TempDir()
	caCertTmp, caKeyTmp := a.Do2(
		proxy.GenerateCA())
	a.No(
		proxy.StoreCA(dir, caCertTmp, caKeyTmp))

	caCert, caKey := a.Do2(
		proxy.LoadCA(dir))
	_ = a.Do(
		proxy.ParseCA(caCert, caKey))

	a.Is(string(caCertTmp), string(caCert))
	a.Is(string(caKeyTmp), string(caKey))
}
