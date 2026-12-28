# Wapty

**Wapty** is a lightweight, self-contained MITM HTTP/HTTPS web security proxy (inspired by Burp Suite) built for both human pentesters and AI agents working together on the same live traffic, SQLite history, Repeater, and Findings.

- **Backend**: Vanilla Go (`net/http`, SQLite via `modernc.org/sqlite` + `sqlc`, typed JSON/SSE RPC via [`srpc`](https://github.com/empijei/srpc))
- **Frontend**: Lit 3 + TypeScript (no framework), bundled and embedded directly into the `wapty` binary
- **AI-Native**: Built-in Model Context Protocol (MCP) server (Streamable HTTP at `/mcp` and stdio bridge via `wapty mcp`) plus a JSON-capable CLI with explicit scope, rate-limit, and human-approval guardrails

---

## Features

- **MITM HTTP/HTTPS Proxy & Persistent History**: Automatic CA generation (`~/.wapty`), live SSE traffic streaming, full-text SQLite search, Original vs. Edited diffs, pretty JSON/dechunked viewer, and "Copy as `curl`".
- **Target Scope & Site Map**: Include/exclude rules (scheme, host glob/regex, path prefix), optional "Record in-scope only" mode, and a derived Host → Path Site Map with one-click scope actions.
- **Live Request/Response Interception**: Pause, inspect, edit (auto-fixing `Content-Length`), forward, or drop traffic in flight, with conditional breakpoint rules.
- **Repeater**: Multi-tab manual request crafting and replay with send history navigation, redirect toggle, timing, and optional History logging (`wapty:repeater`).
- **Match & Replace**: Persistent ordered literal/regex rewrite rules for request/response headers and bodies (presets for stripping CSP/HSTS or injecting headers).
- **Lightweight Fuzzer**: Parameterized `§marker§` fuzzing with custom payloads, built-in wordlists (`common-paths`, `sqli-basic`, `xss-basic`, `auth-bypass`), numeric ranges, concurrency/RPS caps, baseline status/length diffing, and live SSE streaming.
- **Decoder / Inspector**: Client-side Base64, URL, HTML, Hex, Gzip, and JWT decoding/encoding, plus an inline quick-decode bar when selecting text inside the HTTP viewer.
- **Shared Annotations, Findings & Export**: Real-time tags, notes, row highlights, and Findings shared between humans and AI agents, with HAR 1.2 and Markdown assessment report export.

---

## Getting Started

### Prerequisites

- **Go** `1.27+`
- **Node.js** `20+` and `npm` (for building the embedded Lit Web UI)
- *(Optional, for tests/codegen)* Google Chrome (for Lit & Playwright tests), `sqlc`, and `golangci-lint`

### Build & Run

```bash
# 1. Install Web UI dependencies and build the embedded frontend
npm --prefix ui/web-client ci --legacy-peer-deps
make ui

# 2. Build the wapty binary
go build -o wapty ./cmd/wapty

# 3. Start Wapty
./wapty
```

By default, Wapty starts:
- **MITM Proxy**: `http://127.0.0.1:8989`
- **Web UI & API**: `http://127.0.0.1:8080`
- **Data directory**: `~/.wapty` (stores CA cert/key and SQLite project databases)

### Configure Your Browser / Client

1. Point your browser or HTTP client's HTTP/HTTPS proxy to **`127.0.0.1:8989`**.
2. Download the Wapty Root CA certificate from either:
   - **`http://127.0.0.1:8080/ca.crt`** (or click **Download CA Cert** in the Web UI header)
   - **`http://wapty/ca.crt`** (when browsing through the proxy)
3. Import `ca.crt` into your browser's Authorities/Root CA trust store to inspect HTTPS traffic.

Quick launch with Wapty's built-in isolated Chrome launcher (auto-wires proxy & CA SPKI pin without modifying your OS trust store):

```bash
./wapty browser
# Or preview the exact Chrome flags without launching:
./wapty browser -dry-run
```

Quick smoke test with `curl`:

```bash
# Download the CA cert and send a proxied HTTPS request
curl -s http://127.0.0.1:8080/ca.crt -o /tmp/wapty-ca.crt
curl -x http://127.0.0.1:8989 --cacert /tmp/wapty-ca.crt https://example.com
```

Open **`http://127.0.0.1:8080`** to see the request stream live into **HTTP History**.

---

## Server Flags & Project Sessions

```bash
./wapty \
  -proxy-addr 127.0.0.1:8989 \
  -ui-addr    127.0.0.1:8080 \
  -data-dir   ~/.wapty \
  -project    default \
  -dev-ui-dir ""
```

| Flag | Default | Description |
| --- | --- | --- |
| `-proxy-addr` | `127.0.0.1:8989` | Listen address for the MITM HTTP/HTTPS proxy |
| `-ui-addr` | `127.0.0.1:8080` | Listen address for the Web UI, `srpc` API, `/mcp`, and `/ca.crt` |
| `-data-dir` | `~/.wapty` | Directory for CA certificate/key and SQLite project DBs |
| `-project` | `default` | Session database selector (`default` uses `history.db`; any custom name `<name>` uses `<name>.wapty.db`) — also switchable live from the Web UI header |
| `-auth-token` | `$WAPTY_AUTH_TOKEN` | Optional bearer token protecting `/api/*` and `/mcp` endpoints |
| `-dev-ui-dir` | *(empty)* | Serve Web UI files from disk instead of embedded assets (useful during frontend development) |

To isolate separate engagements, pass `-project acme-audit` — Wapty stores its history, scope, rewrite rules, Repeater tabs, annotations, and findings in `<data-dir>/acme-audit.wapty.db`.

---

## Web UI Guide

The Web UI (`http://127.0.0.1:8080`) organizes workflows into 10 tabs, plus header links for **Download CA Cert**, **Export HAR**, and **Export Report (.md)**:

1. **HTTP History**: Live-streaming traffic table with host/method/body/in-scope filters, inline tags/notes/highlights, `agent:*` provenance badges, Original vs. Edited diff viewer, Pretty/Raw modes, inline selection quick-decode, **Copy as `curl`**, and **Send to Repeater**.
2. **Intercept**: Toggle live interception on/off, choose request/response phases and breakpoint rules, inspect the pending queue, edit raw HTTP in place (`Ctrl+Enter` to Forward, `Ctrl+Backspace` to Drop), or **Forward All**.
3. **Repeater**: Multi-tab manual request editor (`Ctrl+Enter` to send) with target bar (`scheme://host:port`), redirect toggle, **Log to History** checkbox, and Back/Forward send history per tab.
4. **Fuzzer**: Define a raw HTTP template with `§marker§` placeholders, choose custom payloads, a built-in wordlist, or a number range, and stream results live with baseline length/status delta highlighting (`Interesting`).
5. **Findings**: Track human- and AI-reported issues with severity filtering, status toggles (`open` / `confirmed` / `false_positive`), and one-click **Inspect `#ID`** jumps back to History evidence.
6. **Site Map**: Aggregated Host → Path tree showing observed methods, status codes, hit counts, and query parameters, with one-click **+ Include Host**, **− Exclude Host**, **+ Scope**, and **Inspect**.
7. **Target Scope**: Manage ordered Include/Exclude rules (scheme, host glob or `re:<regex>`, path prefix) and toggle **Record in-scope traffic only**.
8. **Match & Replace**: Add ordered literal or regex header/body rewrite rules (leave Match empty on a header rule to add/set a header; leave Replace empty to strip matching headers) or load built-in presets.
9. **Decoder**: Encode/decode Base64, URL, HTML entities, Hex, Gzip (Base64), and JWT payloads, with **Use Output as Input** for chained transforms.
10. **AI / MCP**: View the MCP endpoint URL and client config snippets, and configure live agent guardrails (enable/disable active requests, enforce Target Scope, requests/min rate limit, and require human approval in Intercept for mutating methods).

---

## AI Agent Integration (MCP Server)

Wapty exposes an MCP server directly from the running instance so AI coding/security agents can inspect captured traffic, replay requests safely, run bounded fuzz sweeps, annotate entries, populate Repeater tabs, and file Findings that appear live in the Web UI.

### Connecting via Streamable HTTP (Recommended)

Point any Streamable-HTTP-capable MCP client to:

```text
http://127.0.0.1:8080/mcp
```

### Connecting via Stdio Bridge

For clients that expect a stdio MCP command (e.g., Claude Desktop, Claude Code, Cursor, Codex):

```json
{
  "mcpServers": {
    "wapty": {
      "command": "/path/to/wapty",
      "args": ["mcp", "-ui", "http://127.0.0.1:8080"]
    }
  }
}
```

### Available MCP Tools

| Tool | Purpose |
| --- | --- |
| `get_sitemap` | Compact summary of observed hosts, paths, methods, status codes, and query parameters |
| `search_history` | Filter history by scope, host, method, status, tag, or substring with bounded results |
| `get_entry` | Fetch a `RoundTripID` with context-safe options (`headers_only`, `max_body_bytes`, `original`/`edited`) |
| `diff_entries` | Compare two `RoundTripID`s and return a compact status, header, and unified body diff |
| `list_scope` | List configured Target Scope rules and recording settings |
| `list_findings` | List human- and agent-reported findings (filterable by severity/status) |
| `list_rewrite_rules` | List configured Match & Replace rules |
| `add_rewrite_rule` | Add a Match & Replace rule for request/response headers or bodies (guarded) |
| `replay_request` | Replay a historical or crafted request with overrides; logged under `agent:<name>` |
| `send_to_repeater` | Create a pre-populated Repeater tab in the Web UI for human review |
| `annotate_entry` | Attach tags, notes, and highlight colors to a History `RoundTripID` (updates UI live) |
| `report_finding` | Record a finding linked to concrete evidence `RoundTripID`s (updates UI live) |
| `fuzz_request` | Run a bounded, scope-locked `§marker§` fuzz sweep in one call |

### Agent Safety Guardrails

Configurable live in the **AI / MCP** tab:
- **Enforce Target Scope** (enabled by default): rejects active `replay_request` / `fuzz_request` calls targeting out-of-scope hosts.
- **Rate Limit**: caps active agent requests per minute.
- **Require Human Approval for Mutating Requests**: holds non-GET/HEAD/OPTIONS agent requests in the **Intercept** queue until a human forwards or drops them.
- **Full Provenance**: every agent-originated request is recorded in History tagged with `agent:<name>`.

---

## Scriptable CLI Reference

All CLI subcommands communicate with a running Wapty instance (default `-ui http://127.0.0.1:8080`) and support `--json` for shell scripts and automation:

```bash
# Search and inspect captured traffic
wapty history search -host example.com -query token --json
wapty history get 12 --json

# Inspect the aggregated site map
wapty sitemap -in-scope --json

# Replay a captured request with overrides (respects agent guardrails)
wapty replay -from 12 -H "X-Test: 1" -body '{"role":"user"}' -agent script --json

# Manage Target Scope
wapty scope list --json
wapty scope add -host '*.example.com' -path /api
wapty scope add -exclude -host static.example.com

# List or record findings
wapty findings list --json
wapty findings add -title "Missing Auth" -severity high -evidence 12,15 -summary "Verified via replay"

# Export traffic (HAR 1.2) or Findings (Markdown report with HTTP excerpts)
wapty export har    > session.har
wapty export report > report.md

# Run the MCP stdio bridge
wapty mcp -ui http://127.0.0.1:8080
```

---

## Development & Testing

Common tasks are provided via the root [`Makefile`](Makefile):

```bash
# Build frontend + Go packages
make build

# Run Go unit & integration tests (with race detector) + go vet
make test-go

# Run golangci-lint
make lint

# Run Lit web component & axe-core accessibility tests in Chrome
make test-ui

# Run Playwright full-stack E2E tests against the compiled wapty binary
npm --prefix e2e ci        # first time only
make test-e2e

# Run the entire test suite (Go + Lit + Playwright E2E)
make test

# Regenerate sqlc Go code after modifying SQL schemas/queries
make generate
```

For fast frontend iteration, build or watch the UI in `ui/web-client/` and launch Wapty with `-dev-ui-dir ui/web-client/dist` so changes are served directly from disk without rebuilding the Go binary.
