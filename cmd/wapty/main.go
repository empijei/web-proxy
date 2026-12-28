// Package main runs WAPTY.
package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	l "github.com/empijei/web-proxy/log"
	"github.com/empijei/web-proxy/wapty"
)

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		l.Fatalf("Resolve user home dir: %v", err)
	}
	defaultDataDir := filepath.Join(home, ".wapty")

	var cfg wapty.Config
	flag.StringVar(&cfg.ProxyAddr, "proxy-addr", wapty.DefaultProxyAddr, "listen address for the MITM proxy")
	flag.StringVar(&cfg.UIAddr, "ui-addr", wapty.DefaultUIAddr, "listen address for the Web UI and API server")
	flag.StringVar(&cfg.DataDir, "data-dir", defaultDataDir, "directory for CA certificates and SQLite history")
	flag.StringVar(&cfg.DevUIDir, "dev-ui-dir", "", "serve UI assets from a local directory instead of embedded build")
	flag.Parse()

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		l.Fatalf("Create data dir %q: %v", cfg.DataDir, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := wapty.Run(ctx, cfg); err != nil {
		l.Fatalf("Wapty exited with error: %v", err)
	}
}
