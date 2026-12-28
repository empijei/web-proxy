// Package main runs the Wapty proxy server, MCP stdio bridge, and CLI.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/wapty"
)

func main() {
	if err := runMain(); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

func runMain() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(os.Args) > 1 && isSubcommand(os.Args[1]) {
		if err := runCLI(ctx, os.Args[1], os.Args[2:]); err != nil {
			return fmt.Errorf("wapty %s: %w", os.Args[1], err)
		}
		return nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		l.Fatalf("Resolve user home dir: %v", err)
	}
	defaultDataDir := filepath.Join(home, ".wapty")

	var cfg wapty.Config
	flag.StringVar(&cfg.ProxyAddr, "proxy-addr", wapty.DefaultProxyAddr, "listen address for the MITM proxy")
	flag.StringVar(&cfg.UIAddr, "ui-addr", wapty.DefaultUIAddr, "listen address for the Web UI and API server")
	flag.StringVar(&cfg.DataDir, "data-dir", defaultDataDir, "directory for CA certificates and SQLite project databases")
	flag.StringVar(&cfg.ProjectName, "project", "default", "project session name ('default' uses history.db, others use <name>.wapty.db)")
	flag.StringVar(&cfg.DevUIDir, "dev-ui-dir", "", "serve UI assets from a local directory instead of embedded build")
	flag.StringVar(&cfg.AuthToken, "auth-token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token protecting /api/* and /mcp endpoints (prefer WAPTY_AUTH_TOKEN env var)")
	flag.StringVar(&cfg.ProxyAuth, "proxy-auth", os.Getenv("WAPTY_PROXY_AUTH"), "optional Basic Proxy-Authorization credentials 'user:pass' for the MITM proxy (prefer WAPTY_PROXY_AUTH env var)")
	flag.StringVar(&cfg.AllowedHosts, "allowed-hosts", os.Getenv("WAPTY_ALLOWED_HOSTS"), "optional comma-separated extra Host headers allowed by the UI server")
	flag.BoolVar(&cfg.VerifyUpstreamTLS, "verify-upstream-tls", false, "verify upstream HTTPS/WSS server TLS certificates instead of accepting self-signed target certs")
	flag.Parse()

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		l.Fatalf("Create data dir %q: %v", cfg.DataDir, err)
	}
	if info, err := os.Stat(cfg.DataDir); err == nil && info.Mode().Perm()&0o077 != 0 {
		l.Warnf("SECURITY WARNING: data dir %q has permissive mode %o (expected 0700)", cfg.DataDir, info.Mode().Perm())
	}

	if err := wapty.Run(ctx, cfg); err != nil {
		return fmt.Errorf("wapty exited with error: %w", err)
	}
	return nil
}
