// Package netguard enforces dial-time IP and authority blocking to prevent
// self-SSRF (including DNS-alias, non-canonical IP, and DNS-rebinding bypasses)
// against Wapty's own control-plane listeners.
package netguard

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
)

type blockedTarget struct {
	host       string
	port       string
	ip         net.IP
	isLoopback bool
}

// Blocker prevents outbound HTTP/TCP dials to a configured set of listener addresses.
type Blocker struct {
	mu      sync.RWMutex
	targets []blockedTarget
}

// Set replaces the list of blocked host:port listener addresses.
// When an address binds a wildcard IP (0.0.0.0 or ::), all local interface IPs on that port are also blocked.
func (b *Blocker) Set(addrs ...string) {
	parsed := make([]blockedTarget, 0, len(addrs))
	for _, a := range addrs {
		h, p := splitHostPortDefault("", a)
		if h == "" && p == "" {
			continue
		}
		ip := normalizeIP(net.ParseIP(h))
		parsed = append(parsed, blockedTarget{
			host:       strings.ToLower(h),
			port:       p,
			ip:         ip,
			isLoopback: isLoopbackOrUnspecifiedHost(h, ip),
		})
		if h == "" || (ip != nil && ip.IsUnspecified()) {
			for _, localIP := range localInterfaceIPs() {
				parsed = append(parsed, blockedTarget{
					host:       localIP.String(),
					port:       p,
					ip:         localIP,
					isLoopback: localIP.IsLoopback() || localIP.IsUnspecified(),
				})
			}
		}
	}
	b.mu.Lock()
	b.targets = parsed
	b.mu.Unlock()
}

func localInterfaceIPs() []net.IP {
	ifAddrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	out := make([]net.IP, 0, len(ifAddrs))
	for _, a := range ifAddrs {
		var ip net.IP
		switch v := a.(type) {
		case *net.IPNet:
			ip = v.IP
		case *net.IPAddr:
			ip = v.IP
		}
		if nip := normalizeIP(ip); nip != nil {
			out = append(out, nip)
		}
	}
	return out
}

func (b *Blocker) snapshot() []blockedTarget {
	b.mu.RLock()
	out := append([]blockedTarget(nil), b.targets...)
	b.mu.RUnlock()
	return out
}

// IsBlockedAuthority performs a fast pre-dial check against literal hostnames and IPs,
// normalizing scheme default ports (80/443).
func (b *Blocker) IsBlockedAuthority(scheme, authority string) bool {
	targets := b.snapshot()
	if len(targets) == 0 || strings.TrimSpace(authority) == "" {
		return false
	}
	th, tp := splitHostPortDefault(scheme, authority)
	tip := normalizeIP(net.ParseIP(th))
	tLoop := isLoopbackOrUnspecifiedHost(th, tip)
	for _, bt := range targets {
		if bt.port != "" && tp != "" && bt.port != tp {
			continue
		}
		if strings.EqualFold(th, bt.host) {
			return true
		}
		if tip != nil && bt.ip != nil && tip.Equal(bt.ip) {
			return true
		}
		if tLoop && bt.isLoopback && (bt.port == "" || bt.port == tp) {
			return true
		}
	}
	return false
}

// IsBlockedIPPort reports whether a resolved IP and port match a blocked listener.
func (b *Blocker) IsBlockedIPPort(ip net.IP, port string) bool {
	targets := b.snapshot()
	if len(targets) == 0 || ip == nil {
		return false
	}
	nip := normalizeIP(ip)
	ipLoop := nip.IsLoopback() || nip.IsUnspecified()
	for _, bt := range targets {
		if bt.port != "" && port != "" && bt.port != port {
			continue
		}
		if bt.ip != nil && nip.Equal(bt.ip) {
			return true
		}
		if ipLoop && bt.isLoopback && (bt.port == "" || bt.port == port) {
			return true
		}
	}
	return false
}

// DialContext returns a net.Dialer-compatible DialContext function that resolves DNS,
// rejects connections if any resolved IP targets a blocked control-plane listener, and
// dials the validated IP directly (preventing DNS-alias and DNS-rebinding TOCTOU bypasses).
func (b *Blocker) DialContext(base *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if base == nil {
		base = &net.Dialer{}
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		targets := b.snapshot()
		if len(targets) == 0 {
			return base.DialContext(ctx, network, addr)
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid dial address %q: %w", addr, err)
		}
		host = strings.Trim(host, "[]")
		if ip := net.ParseIP(host); ip != nil {
			if b.IsBlockedIPPort(ip, port) {
				return nil, fmt.Errorf("target %s matches Wapty's own control plane and is blocked", addr)
			}
			return base.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP addresses found for %q", host)
		}
		for _, ipAddr := range ips {
			if b.IsBlockedIPPort(ipAddr.IP, port) {
				return nil, fmt.Errorf("target %s resolves to blocked control-plane address %s", addr, ipAddr.IP.String())
			}
		}
		var lastErr error
		for _, ipAddr := range ips {
			target := net.JoinHostPort(ipAddr.IP.String(), port)
			conn, dialErr := base.DialContext(ctx, network, target)
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

func normalizeIP(ip net.IP) net.IP {
	if ip == nil {
		return nil
	}
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	return ip
}

func isLoopbackOrUnspecifiedHost(host string, ip net.IP) bool {
	if strings.EqualFold(host, "localhost") || host == "0.0.0.0" || host == "::" {
		return true
	}
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}

func defaultPortForScheme(scheme string) string {
	switch strings.ToLower(strings.TrimSpace(scheme)) {
	case "http", "ws":
		return "80"
	case "https", "wss":
		return "443"
	default:
		return ""
	}
}

func splitHostPortDefault(scheme, addr string) (host, port string) {
	trimmed := strings.TrimSpace(addr)
	if h, p, err := net.SplitHostPort(trimmed); err == nil {
		return strings.Trim(h, "[]"), p
	}
	return strings.Trim(trimmed, "[]"), defaultPortForScheme(scheme)
}
