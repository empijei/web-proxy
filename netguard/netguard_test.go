package netguard_test

import (
	"net"
	"strings"
	"testing"

	"github.com/empijei/tst"
	"github.com/empijei/web-proxy/netguard"
)

func TestBlockerHandlesAliasesIPv4MappedAndDefaultPorts(t *testing.T) {
	a := tst.Go(t)

	var b netguard.Blocker
	b.Set("127.0.0.1:8080")

	a.Is(true, b.IsBlockedAuthority("http", "127.0.0.1:8080"))
	a.Is(true, b.IsBlockedAuthority("http", "localhost:8080"))
	a.Is(true, b.IsBlockedAuthority("http", "[::1]:8080"))
	a.Is(true, b.IsBlockedAuthority("http", "[::ffff:127.0.0.1]:8080"))
	a.Is(false, b.IsBlockedAuthority("http", "127.0.0.1:9090"))
	a.Is(false, b.IsBlockedAuthority("http", "example.com:8080"))

	// Dial-time check catches IPv4-mapped IPv6 and loopback variants.
	a.Is(true, b.IsBlockedIPPort(net.ParseIP("::ffff:127.0.0.1"), "8080"))
	a.Is(true, b.IsBlockedIPPort(net.ParseIP("127.0.0.2"), "8080"))
	a.Is(false, b.IsBlockedIPPort(net.ParseIP("127.0.0.1"), "9999"))

	// DialContext blocks localhost:8080 even when passed as hostname or IP literal.
	dialFn := b.DialContext(&net.Dialer{})
	_, err := dialFn(t.Context(), "tcp", "localhost:8080")
	a.Is(true, err != nil && strings.Contains(err.Error(), "control-plane"))

	// Default port normalization works for port 80 / 443 listeners.
	b.Set("127.0.0.1:80")
	a.Is(true, b.IsBlockedAuthority("http", "127.0.0.1"))
	a.Is(true, b.IsBlockedAuthority("http", "localhost"))
	a.Is(false, b.IsBlockedAuthority("https", "127.0.0.1"))

	// Wildcard listener (0.0.0.0:8080) blocks every local host interface IP on port 8080.
	b.Set("0.0.0.0:8080")
	a.Is(true, b.IsBlockedIPPort(net.ParseIP("127.0.0.1"), "8080"))
	ifAddrs, err := net.InterfaceAddrs()
	a.No(err)
	for _, addr := range ifAddrs {
		if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP != nil {
			a.Is(true, b.IsBlockedIPPort(ipNet.IP, "8080"))
			a.Is(false, b.IsBlockedIPPort(ipNet.IP, "9090"))
		}
	}
}
