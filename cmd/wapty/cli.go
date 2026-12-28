package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/empijei/srpc"
	"github.com/empijei/web-proxy/mcp"
	"github.com/empijei/web-proxy/ui"
	"github.com/empijei/web-proxy/wapty"
)

const defaultUIOrigin = "http://" + wapty.DefaultUIAddr

type bearerRoundTripper struct {
	base  http.RoundTripper
	token string
}

func (b bearerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(clone)
}

func remoteEndpoint[Resp, Req any](origin, token string, ep *srpc.Endpoint[Resp, Req]) (srpc.Procedure[Resp, Req], error) {
	cleanOrigin := strings.TrimRight(strings.TrimSpace(origin), "/")
	cleanToken := strings.TrimSpace(token)
	if cleanToken == "" {
		return ep.RemoteWithOrigin(cleanOrigin), nil
	}
	client := &http.Client{
		Transport: bearerRoundTripper{
			base:  http.DefaultTransport,
			token: cleanToken,
		},
	}
	tr, err := srpc.NewTransport(cleanOrigin, client, nil)
	if err != nil {
		return nil, fmt.Errorf("create srpc transport: %w", err)
	}
	return ep.Remote(tr), nil
}

func isSubcommand(arg string) bool {
	switch arg {
	case "mcp", "history", "sitemap", "replay", "findings", "scope", "export", "browser":
		return true
	default:
		return false
	}
}

func runCLI(ctx context.Context, cmd string, args []string) error {
	switch cmd {
	case "mcp":
		return runMCP(ctx, args)
	case "history":
		return runHistory(ctx, args)
	case "sitemap":
		return runSitemap(ctx, args)
	case "replay":
		return runReplay(ctx, args)
	case "findings":
		return runFindings(ctx, args)
	case "scope":
		return runScope(ctx, args)
	case "export":
		return runExport(ctx, args)
	case "browser":
		return runBrowser(ctx, args)
	default:
		return fmt.Errorf("unknown subcommand %q", cmd)
	}
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func runMCP(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	uiOrigin := fs.String("ui", defaultUIOrigin, "origin URL of running Wapty UI/API server")
	token := fs.String("token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token for /mcp")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return mcp.ServeStdioBridgeWithToken(ctx, *uiOrigin, *token, os.Stdin, os.Stdout)
}

func runHistory(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: wapty history <search|get> [flags]")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "search":
		fs := flag.NewFlagSet("history search", flag.ContinueOnError)
		uiOrigin := fs.String("ui", defaultUIOrigin, "Wapty UI/API origin")
		token := fs.String("token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token")
		host := fs.String("host", "", "filter by host substring")
		method := fs.String("method", "", "filter by HTTP method")
		query := fs.String("query", "", "substring search across URL, headers, and bodies")
		inScope := fs.Bool("in-scope", false, "only return in-scope entries")
		limit := fs.Int("limit", 50, "max entries to return") //nolint:mnd // Sensible CLI default.
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		rpc, err := remoteEndpoint(*uiOrigin, *token, &ui.HistorySearchEP)
		if err != nil {
			return err
		}
		res, err := rpc(ctx, ui.HistorySearchRequest{
			Host:        *host,
			Method:      *method,
			Query:       *query,
			InScopeOnly: *inScope,
			Limit:       *limit,
		})
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(res)
		}
		for _, e := range res.Entries {
			fmt.Printf("#%d %s %s://%s%s -> %d (%s)\n", e.ID, e.Method, e.Scheme, e.Host, e.PathAndQuery, e.StatusCode, e.ProxyName)
		}
		return nil

	case "get":
		fs := flag.NewFlagSet("history get", flag.ContinueOnError)
		uiOrigin := fs.String("ui", defaultUIOrigin, "Wapty UI/API origin")
		token := fs.String("token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token")
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() < 1 {
			return errors.New("usage: wapty history get [flags] <id>")
		}
		idVal, err := strconv.ParseUint(fs.Arg(0), 10, 64)
		if err != nil {
			return fmt.Errorf("invalid roundtrip ID %q: %w", fs.Arg(0), err)
		}
		rpc, err := remoteEndpoint(*uiOrigin, *token, &ui.HistoryEntryEP)
		if err != nil {
			return err
		}
		res, err := rpc(ctx, ui.HistoryEntryRequest{ID: ui.RoundTripID(idVal)})
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(res)
		}
		fmt.Printf("=== REQUEST #%d ===\n%s\n=== RESPONSE #%d ===\n%s\n",
			res.Metadata.ID, res.OriginalRequest, res.Metadata.ID, res.OriginalResponse)
		return nil

	default:
		return fmt.Errorf("unknown history subcommand %q (want search or get)", sub)
	}
}

func runSitemap(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("sitemap", flag.ContinueOnError)
	uiOrigin := fs.String("ui", defaultUIOrigin, "Wapty UI/API origin")
	token := fs.String("token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token")
	host := fs.String("host", "", "filter by host substring")
	inScope := fs.Bool("in-scope", false, "only include in-scope endpoints")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rpc, err := remoteEndpoint(*uiOrigin, *token, &ui.HistorySitemapEP)
	if err != nil {
		return err
	}
	res, err := rpc(ctx, ui.HistorySitemapRequest{Host: *host, InScopeOnly: *inScope})
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(res)
	}
	for _, ep := range res.Endpoints {
		fmt.Printf("%s://%s%s [%s] count=%d\n", ep.Scheme, ep.Host, ep.Path, strings.Join(ep.Methods, ","), ep.Count)
	}
	return nil
}

type headerFlags []string

func (h *headerFlags) String() string     { return strings.Join(*h, ", ") }
func (h *headerFlags) Set(v string) error { *h = append(*h, v); return nil }

func runReplay(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	uiOrigin := fs.String("ui", defaultUIOrigin, "Wapty UI/API origin")
	token := fs.String("token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token")
	fromID := fs.Uint64("from", 0, "source history RoundTripID to replay")
	scheme := fs.String("scheme", "", "override target scheme")
	host := fs.String("host", "", "override target host")
	port := fs.Int("port", 0, "override target port")
	method := fs.String("method", "", "override HTTP method")
	reqPath := fs.String("path", "", "override path/query")
	body := fs.String("body", "", "override request body")
	hasBody := false
	agentName := fs.String("agent", "cli", "agent/script name for History provenance")
	follow := fs.Bool("follow", false, "follow HTTP redirects")
	asJSON := fs.Bool("json", false, "output JSON")
	var hdrs headerFlags
	fs.Var(&hdrs, "H", "header override 'Name: Value' (repeatable)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "body" {
			hasBody = true
		}
	})

	setHeaders := map[string]string{}
	for _, raw := range hdrs {
		k, v, ok := strings.Cut(raw, ":")
		if !ok {
			return fmt.Errorf("invalid -H header %q (want 'Name: Value')", raw)
		}
		setHeaders[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	var bodyPtr *string
	if hasBody {
		bodyPtr = body
	}

	rpc, err := remoteEndpoint(*uiOrigin, *token, &ui.AgentReplayEP)
	if err != nil {
		return err
	}
	res, err := rpc(ctx, ui.AgentReplayRequest{
		SourceRoundTripID: ui.RoundTripID(*fromID),
		Scheme:            *scheme,
		Host:              *host,
		Port:              *port,
		Method:            *method,
		Path:              *reqPath,
		SetHeaders:        setHeaders,
		Body:              bodyPtr,
		FollowRedirects:   *follow,
		AgentName:         *agentName,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		return printJSON(res)
	}
	fmt.Printf("Recorded #%d -> %d (%d B, %d ms)\n%s\n\n%s\n",
		res.RoundTripID, res.StatusCode, res.ResponseBytes, res.DurationMS, res.ResponseHeaders, res.ResponseBody)
	return nil
}

func runFindings(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: wapty findings <list|add> [flags]")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		fs := flag.NewFlagSet("findings list", flag.ContinueOnError)
		uiOrigin := fs.String("ui", defaultUIOrigin, "Wapty UI/API origin")
		token := fs.String("token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token")
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		rpc, err := remoteEndpoint(*uiOrigin, *token, &ui.FindingsListEP)
		if err != nil {
			return err
		}
		res, err := rpc(ctx, ui.FindingsListRequest{})
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(res)
		}
		for _, f := range res.Findings {
			fmt.Printf("#%d [%s/%s] %s (by %s)\n", f.ID, f.Severity, f.Status, f.Title, f.Author)
		}
		return nil

	case "add":
		fs := flag.NewFlagSet("findings add", flag.ContinueOnError)
		uiOrigin := fs.String("ui", defaultUIOrigin, "Wapty UI/API origin")
		token := fs.String("token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token")
		title := fs.String("title", "", "finding title")
		severity := fs.String("severity", "info", "severity (critical|high|medium|low|info)")
		summary := fs.String("summary", "", "finding summary")
		evidence := fs.String("evidence", "", "comma-separated RoundTripIDs")
		author := fs.String("author", "agent:cli", "finding author")
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		var evIDs []ui.RoundTripID
		if strings.TrimSpace(*evidence) != "" {
			for part := range strings.SplitSeq(*evidence, ",") {
				idVal, err := strconv.ParseUint(strings.TrimSpace(part), 10, 64)
				if err != nil {
					return fmt.Errorf("invalid evidence ID %q: %w", part, err)
				}
				evIDs = append(evIDs, ui.RoundTripID(idVal))
			}
		}
		rpc, err := remoteEndpoint(*uiOrigin, *token, &ui.FindingsCreateEP)
		if err != nil {
			return err
		}
		res, err := rpc(ctx, ui.FindingCreateRequest{
			Title:       *title,
			Severity:    *severity,
			Summary:     *summary,
			EvidenceIDs: evIDs,
			Author:      *author,
		})
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(res)
		}
		fmt.Printf("Created finding #%d [%s] %s\n", res.Finding.ID, res.Finding.Severity, res.Finding.Title)
		return nil

	default:
		return fmt.Errorf("unknown findings subcommand %q (want list or add)", sub)
	}
}

func runScope(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: wapty scope <list|add> [flags]")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list":
		fs := flag.NewFlagSet("scope list", flag.ContinueOnError)
		uiOrigin := fs.String("ui", defaultUIOrigin, "Wapty UI/API origin")
		token := fs.String("token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token")
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		rpc, err := remoteEndpoint(*uiOrigin, *token, &ui.ScopeListEP)
		if err != nil {
			return err
		}
		res, err := rpc(ctx, ui.ScopeListRequest{})
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(res)
		}
		for _, r := range res.Rules {
			kind := "include"
			if r.Exclude {
				kind = "exclude"
			}
			fmt.Printf("#%d [%s enabled=%v] scheme=%s host=%s path=%s\n", r.ID, kind, r.Enabled, r.Scheme, r.HostPattern, r.PathPrefix)
		}
		return nil

	case "add":
		fs := flag.NewFlagSet("scope add", flag.ContinueOnError)
		uiOrigin := fs.String("ui", defaultUIOrigin, "Wapty UI/API origin")
		token := fs.String("token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token")
		exclude := fs.Bool("exclude", false, "create an exclude rule")
		scheme := fs.String("scheme", "", "scheme (http|https)")
		host := fs.String("host", "", "host pattern (glob or re:...)")
		reqPath := fs.String("path", "", "path prefix")
		asJSON := fs.Bool("json", false, "output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		rpc, err := remoteEndpoint(*uiOrigin, *token, &ui.ScopeAddEP)
		if err != nil {
			return err
		}
		res, err := rpc(ctx, ui.ScopeAddRequest{
			Exclude:     *exclude,
			Scheme:      *scheme,
			HostPattern: *host,
			PathPrefix:  *reqPath,
		})
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(res)
		}
		fmt.Printf("Added scope rule #%d\n", res.Rule.ID)
		return nil

	default:
		return fmt.Errorf("unknown scope subcommand %q (want list or add)", sub)
	}
}

func runExport(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: wapty export <har|report> [-ui http://127.0.0.1:8080]")
	}
	sub := args[0]
	fs := flag.NewFlagSet("export "+sub, flag.ContinueOnError)
	uiOrigin := fs.String("ui", defaultUIOrigin, "Wapty UI/API origin")
	token := fs.String("token", os.Getenv("WAPTY_AUTH_TOKEN"), "optional bearer token")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	var path string
	switch sub {
	case "har":
		path = ui.ExportHARPath
	case "report":
		path = ui.ExportReportPath
	default:
		return fmt.Errorf("unknown export format %q (want har or report)", sub)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(*uiOrigin, "/")+path, nil) //nolint:gosec // Operator-configured Wapty UI origin.
	if err != nil {
		return err
	}
	if *token != "" {
		req.Header.Set("Authorization", "Bearer "+*token)
	}
	resp, err := http.DefaultClient.Do(req) //nolint:gosec // Operator-configured Wapty UI origin.
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("export failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	_, err = io.Copy(os.Stdout, resp.Body)
	return err
}
