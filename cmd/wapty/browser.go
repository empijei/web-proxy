package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/empijei/web-proxy/proxy"
	"github.com/empijei/web-proxy/ui"
	"github.com/empijei/web-proxy/wapty"
)

const maxCACertBytes = 1024 * 1024

func findBrowserBinary(explicit string) (string, error) {
	if explicit != "" {
		return exec.LookPath(explicit)
	}
	candidates := []string{
		"google-chrome-stable",
		"google-chrome",
		"chromium",
		"chromium-browser",
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	}
	for _, bin := range candidates {
		if path, err := exec.LookPath(bin); err == nil {
			return path, nil
		}
	}
	return "", errors.New("no Chrome or Chromium binary found in PATH (pass -bin /path/to/chrome)")
}

func fetchCACert(ctx context.Context, uiOrigin string, allowInsecureRemote bool) ([]byte, error) {
	parsed, err := url.Parse(strings.TrimSpace(uiOrigin))
	if err != nil {
		return nil, fmt.Errorf("parse -ui URL %q: %w", uiOrigin, err)
	}
	if !allowInsecureRemote && parsed.Scheme != "https" && !ui.IsLoopbackHost(parsed.Host) {
		return nil, fmt.Errorf("refusing to fetch CA certificate over plaintext HTTP from non-loopback origin %q (use https:// or pass -allow-insecure-remote-ca)", uiOrigin)
	}
	target := strings.TrimRight(uiOrigin, "/") + ui.CACertPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch CA cert from %s: %w", target, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch CA cert from %s: HTTP %d", target, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxCACertBytes))
}

func runBrowser(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("browser", flag.ContinueOnError)
	uiOrigin := fs.String("ui", defaultUIOrigin, "Wapty UI/API origin to fetch CA certificate from")
	proxyAddr := fs.String("proxy", "http://"+wapty.DefaultProxyAddr, "Wapty proxy URL")
	binFlag := fs.String("bin", "", "explicit Chrome/Chromium binary path")
	dryRun := fs.Bool("dry-run", false, "print the launch command without starting the browser")
	allowInsecureRemote := fs.Bool("allow-insecure-remote-ca", false, "allow fetching CA cert over plaintext HTTP from a non-loopback -ui origin")
	if err := fs.Parse(args); err != nil {
		return err
	}

	caPEM, err := fetchCACert(ctx, *uiOrigin, *allowInsecureRemote)
	if err != nil {
		return err
	}
	spkiPin, err := proxy.CertSPKIPinPEM(caPEM)
	if err != nil {
		return fmt.Errorf("compute CA SPKI pin: %w", err)
	}

	profileDir, err := os.MkdirTemp("", "wapty-chrome-*")
	if err != nil {
		return fmt.Errorf("create temp browser profile: %w", err)
	}

	chromeArgs := []string{
		"--proxy-server=" + *proxyAddr,
		"--ignore-certificate-errors-spki-list=" + spkiPin,
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
	}
	if fs.NArg() > 0 {
		chromeArgs = append(chromeArgs, fs.Args()...)
	} else {
		chromeArgs = append(chromeArgs, *uiOrigin)
	}

	if *dryRun {
		bin := *binFlag
		if bin == "" {
			if found, err := findBrowserBinary(""); err == nil {
				bin = found
			} else {
				bin = "google-chrome"
			}
		}
		quoted := make([]string, 0, len(chromeArgs)+1)
		quoted = append(quoted, shellQuote(bin))
		for _, a := range chromeArgs {
			quoted = append(quoted, shellQuote(a))
		}
		fmt.Println(strings.Join(quoted, " "))
		_ = os.RemoveAll(profileDir)
		return nil
	}

	bin, err := findBrowserBinary(*binFlag)
	if err != nil {
		_ = os.RemoveAll(profileDir)
		return err
	}
	defer func() { _ = os.RemoveAll(profileDir) }()

	cmd := exec.CommandContext(ctx, bin, chromeArgs...) //nolint:gosec // Operator-requested browser launch.
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
