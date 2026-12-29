# Wapty Roadmap (`TODO.md`)

Incremental, workable MVPs to evolve **Wapty** into a minimal Burp Suite replacement with first-class AI agent integration.

## Constraints & Architecture Principles

- **Backend**: Vanilla Go (`net/http`, `database/sql`, `sqlc` + SQLite via `modernc.org/sqlite`, `github.com/empijei/srpc`).
- **Frontend**: Lit 3 + TypeScript with no framework (`ui/web-client`, built with Rollup, reusable `wtk-*` web components).
- **Single source of truth**: Every capability is exposed as a typed `srpc` procedure backed by SQLite so the Web UI, CLI, and AI agents share the exact same backend operations and live state.

---

## Current Baseline (Done)

- [x] MITM HTTP/HTTPS proxy (`proxy/`) with CA generation/storage (`~/.wapty`), pluggable request/response interceptor middleware, and monotonic `RoundTripID`s (`SetLastID` for restart continuity).
- [x] Persistent SQLite + `sqlc` history storage (`history/`) recording metadata plus original/edited raw requests and responses across restarts.
- [x] Live history metadata SSE endpoint (`srpc.NewEndpointSeq` at `/api/history/traffic`) with multicast fan-out.
- [x] Initial Lit + TypeScript frontend scaffold (`ui/web-client/`) with `wtk-table`, `wtk-tabs`, `wtk-divider`, and `srpc` JSON/SSE client helpers.

---

## MVP 1 — Live HTTP History Viewer (End-to-End Traffic Inspector)

**Outcome**: Start `wapty`, configure browser proxy, open the Web UI, watch historical and live traffic stream in, filter/search it, and inspect full raw requests and responses.

### Backend (`wapty/`, `history/`, `ui/`)
- [x] Add CLI flags to `cmd/wapty` (`-proxy-addr` default `127.0.0.1:8989`, `-ui-addr` default `127.0.0.1:8080`, `-data-dir` default `~/.wapty`, `-dev-ui-dir` for live frontend development) and graceful shutdown (`signal.NotifyContext`, `http.Server.Shutdown`).
- [x] Serve the `srpc` API (`ui/api.Setup`) and embedded frontend assets (`//go:embed` of `ui/web-client/dist`) on the UI HTTP server in `wapty.Run`.
- [x] Add CA certificate download endpoint (`GET /ca.crt` on the UI server, and optional proxy intercept for `http://wapty/ca.crt`) for quick browser/OS import.
- [x] Add `HistoryEntryEP` (`GET /api/history/entry`) returning full original/edited request and response payloads for a given `RoundTripID` (keeping `/api/history/traffic` lightweight/metadata-only).
- [x] Add `sqlc` query + `srpc` endpoint for server-side history search/filtering (host, method, status code range, content-type, substring search across URL/headers/body, pagination).

### Frontend (`ui/web-client/`)
- [x] Clean up `srpc` clients: deduplicate `HTTPError` across `api-client.ts` and `api-client-json.ts`; update `SSEController` to call `this.host.requestUpdate()`, surface connection state/reconnect, and deliver streamed items cleanly to components.
- [x] Upgrade `wtk-table`: row selection state + event, column sorting, keyboard navigation (`ArrowUp`/`ArrowDown`), and virtual scrolling for large histories.
- [x] Create `wtk-http-viewer` component: raw HTTP display with line wrapping toggle, Original vs. Edited tabs/diff, pretty-printed JSON body view, and "Copy as `curl`" button.
- [x] Replace placeholder demo in `wapty-app` with the real **Proxy → HTTP History** view: filter/search bar + `wtk-divider` splitting the live `wtk-table` and side-by-side Request/Response `wtk-http-viewer` panes.

### Verification & E2E Harness
- [x] Full-stack Go integration test (`wapty/wapty_test.go`) exercising live MITM HTTPS proxying, `/ca.crt`, SSE traffic streaming, entry lookup, SQLite search, and persistence across `wapty.Run` restarts.
- [x] Playwright browser E2E suite (`e2e/`) driving the compiled `wapty` binary in system Chrome across Lit Shadow DOM, plus root `magefile.go` (`go tool mage test`, `test:go`, `test:ui`, `test:e2e`, `lint`).

---

## MVP 2 — Scope & Live Request/Response Interception

**Outcome**: Define target scope and intercept, inspect, edit, forward, or drop live requests and responses in flight.

### Backend (`scope/`, `intercept/`, `history/`, `ui/`)
- [x] Add SQLite table (`sqlc`) and `srpc` CRUD endpoints for **Target Scope** rules (include/exclude patterns by scheme, host regex/glob, path prefix).
- [x] Implement `intercept/` package as a `proxy` request/response middleware:
  - [x] Global intercept on/off toggle + conditional breakpoint rules (in-scope only, host/path/method/content-type match, request and/or response phase).
  - [x] Pending queue holding intercepted roundtrips until resolved (`Forward`, `ForwardEdited`, `Drop`, or `ForwardAll` when intercept is turned off), cancelling cleanly if the client disconnects.
  - [x] Parse edited raw HTTP (`http.ReadRequest` / `http.ReadResponse`), fix `Content-Length` automatically unless disabled, and set `rt.RequestEdited` / `rt.ResponseEdited` so `history` records both original and modified payloads.
  - [x] Expose `srpc` endpoints: SSE stream of pending intercepted items + JSON procedures to toggle intercept, resolve items, and manage breakpoint rules.
- [x] Add optional "Record in-scope only" setting so noisy background browser traffic can be ignored.

### Frontend (`ui/web-client/`)
- [x] Create `wtk-http-editor` component (monospace editable raw HTTP view with dirty indicator, quick header/body helpers, and keyboard shortcuts for Forward/Drop).
- [x] Add **Proxy → Intercept** tab: On/Off toggle with live pending-count badge, pending queue selector, `wtk-http-editor`, and Forward / Drop / Forward All controls.
- [x] Add **Target → Scope** tab and an "In-scope only" toggle in the HTTP History filter bar.

---

## MVP 3 — Repeater (Manual Request Crafting & Replay)

**Outcome**: Send any captured request to Repeater, modify headers/body/target freely, replay it, inspect the response and timing, and step through send history.

### Backend (`repeater/`, `ui/`)
- [x] Implement `repeater/` engine to execute crafted raw HTTP requests against a target (`scheme`, `host`, `port`, TLS toggle, optional follow-redirects, timeout, elapsed duration measurement).
- [x] Persist Repeater tabs and per-tab send/receive history in SQLite via `sqlc`, linking back to the originating `RoundTripID` when cloned from History.
- [x] Optionally log replayed requests into `history` with `ProxyName = "wapty:repeater"` so all testing traffic stays searchable and auditable.
- [x] Expose `srpc` endpoints for managing Repeater tabs (create, list, rename, close, clone from `RoundTripID`) and sending requests.

### Frontend (`ui/web-client/`)
- [x] Extend `wtk-tabs` to support closable/addable/renameable tabs (needed for multi-tab Repeater).
- [x] Add **Repeater** top-level tab: target bar (`scheme://host:port`), split `wtk-divider` with `wtk-http-editor` (request) and `wtk-http-viewer` (response + status/size/latency), Send button (`Ctrl+Enter`), and Back/Forward tab send history.
- [x] Add "Send to Repeater" action in HTTP History and Intercept views.

---

## MVP 4 — AI Agent Integration (MCP Server, CLI & Shared Findings)

**Outcome**: Human pentesters and AI agents (Claude Code, Antigravity, Codex, Gemini CLI, custom scripts) collaborate in real time against the same live proxy, SQLite history, Repeater, and Findings list—with explicit safety guardrails.

### Shared Collaboration Model (Backend + SQLite/`sqlc`)
- [x] Add `annotations` table (`RoundTripID`, tags, freeform note, highlight color, author) + `srpc` endpoints and live SSE updates.
- [x] Add `findings` table (id, title, severity, status `open|confirmed|false_positive`, summary, evidence `RoundTripID`s, reproduction request, author `human` or `agent:<name>`, timestamps) + `srpc` CRUD and SSE stream.
- [x] Tag all agent-originated HTTP traffic with `ProxyName = "agent:<name>"` for full provenance in History.

### MCP Server (`mcp/`)
- [x] Expose a built-in MCP server (both `wapty mcp` stdio bridge talking to the running instance over `srpc`, and Streamable HTTP at `/mcp` on the UI server).
- [x] **Context-efficient read tools** (designed to avoid blowing up agent context windows):
  - [x] `get_sitemap` — compact summary of observed hosts, paths, methods, status codes, and parameter names.
  - [x] `search_history` — filter by scope, host, method, status, tag, regex, or time window; return concise metadata + bounded snippets.
  - [x] `get_entry` — fetch a `RoundTripID` with granularity options (`headers_only`, `max_body_bytes`, `original` vs `edited`, base64/skip binary bodies).
  - [x] `list_scope` / `list_findings`.
- [x] **Active & collaborative tools**:
  - [x] `replay_request` — replay a `RoundTripID` with targeted modifications (headers, query params, body, or raw HTTP) and return the new `RoundTripID` + response summary.
  - [x] `send_to_repeater` — create a pre-populated Repeater tab in the UI for the human to inspect or send manually.
  - [x] `annotate_entry` — tag, highlight, or attach analysis notes to a `RoundTripID`.
  - [x] `report_finding` — log a suspected vulnerability linked to concrete evidence `RoundTripID`s.
- [x] **Agent Guardrails**:
  - [x] Enforce Target Scope by default on `replay_request` (reject out-of-scope targets unless explicitly allowed).
  - [x] Configurable rate limit (requests/sec) and optional "Hold agent active requests in Intercept queue for human approval" mode (especially for non-GET methods).

### Scriptable CLI (`cmd/wapty`)
- [x] Add `srpc`-backed CLI subcommands (`wapty history search`, `wapty history get <id>`, `wapty replay`, `wapty findings list`, `wapty scope`) with `--json` output for shell-based agents and scripts.

### Frontend (`ui/web-client/`)
- [x] Display tags, notes, highlight colors, and `agent:*` provenance badges in HTTP History, live-updating via SSE.
- [x] Add **Findings** tab listing human and AI-reported issues with severity filtering, status toggles, and one-click jump to evidence `RoundTripID` or Repeater.
- [x] Add **AI / Guardrails** status panel (MCP endpoint URL/config snippet, scope-lock toggle, rate limit, require-approval toggle).

---

## MVP 5 — Site Map, Match & Replace, Decoder & Lightweight Fuzzer

**Outcome**: Cover the remaining daily-driver Burp workflows while staying lean.

### Site Map & Utilities
- [x] **Target → Site Map**: derive a host/path tree from SQLite history (`sqlc` aggregation query + `srpc` endpoint) with one-click "Add to Scope" / "Exclude from Scope".
- [x] **Match & Replace** (`proxy` middleware + SQLite + `srpc`): ordered regex/literal rewrite rules on request/response headers and bodies (e.g., auto-inject auth tokens, strip security headers during testing).
- [x] **Decoder / Inspector** (client-side Lit component): Base64, URL, HTML, Hex, Gzip, and JWT inspection, plus quick decode popover on text selection inside `wtk-http-viewer`.

### Lightweight Fuzzer (Intruder Replacement)
- [x] Backend fuzzer runner with placeholder markers (`§payload§`), built-in wordlists/number ranges, concurrency & rate-limit caps, and `srpc` SSE progress stream reporting status, response length, timing, and diff highlights.
- [x] Expose `fuzz_request` MCP tool (scope-locked and rate-limited) so AI agents can run structured boundary/wordlist tests in one call instead of serial single-request loops.
- [x] Frontend **Fuzzer** tab (`wtk-http-editor` with marker highlights + live results `wtk-table`).

### Session & Export
- [x] Project switching / new session DB (`*.wapty.db`) management.
- [x] Export history to HAR and export Findings to a Markdown report (including raw HTTP request/response excerpts).

---

## MVP 6 — Daily-Driver Polish, Diffing, WebSockets & Packaging

**Outcome**: Close the remaining real-world ergonomics, protocol, and packaging gaps so Wapty feels effortless on live web engagements.

### Proxy & Inspection Ergonomics
- [x] **Auto-decompression & binary previews** (`wtk-http-viewer` / `history/`): transparently decompress `Content-Encoding` (`gzip`, `br`, `deflate`) in Pretty mode (while preserving wire-exact Raw view) and show clean hex dump / image previews for binary payloads.
- [x] **`wapty browser` launcher**: launch an isolated Chrome/Chromium profile pre-configured with `--proxy-server` and `--ignore-certificate-errors-spki-list=<CA SPKI hash>` (Burp's "Open Browser" equivalent), plus a copyable launch command in the Web UI.
- [x] **HTTP History context menu & noise filters**: right-click row menu (*Send to Repeater*, *Send to Fuzzer*, *Add Host to Scope*, *Exclude Host*, *Copy URL*, *Copy as `curl`*, *Highlight*) and one-click **Hide static assets** (`.js`, `.css`, images, fonts) + `agent:*` / `Has note` filter chips.

### Diffing, Live Projects & Protocols
- [x] **Diff / Comparer view**: inline diff between Original vs. Edited payloads inside `wtk-http-viewer`, plus a lightweight Comparer to diff any two `RoundTripID`s or Repeater responses side by side.
- [x] **Live project switching in the Web UI**: turn the header `Project` pill into a dropdown listing discovered `*.wapty.db` sessions with **+ New Project** to swap active SQLite databases without restarting `wapty`.
- [x] **WebSocket frame capture**: intercept and record WebSocket handshake + frames (`client → server` / `server → client`) in SQLite and display live streams in the Web UI.

### AI / MCP Hardening & Tools
- [x] **`diff_entries` MCP tool**: compare two `RoundTripID`s server-side and return a compact status/header/body diff without dumping full bodies into the agent's context window.
- [x] **`list_rewrite_rules` / `add_rewrite_rule` MCP tools**: allow guarded agent management of Match & Replace rules (e.g., swapping auth tokens across requests).
- [x] **Optional bearer-token auth for `/mcp` & UI**: protect the UI/API/MCP server when `-ui-addr` is bound beyond `127.0.0.1`, plus a header read-only kill switch for agent active requests.

### CI & Engineering Hygiene
- [x] **GitHub Actions CI (`.github/workflows/ci.yml`)**: run `go tool mage test:go`, `golangci-lint`, `go tool mage test:ui`, and `go tool mage test:e2e` automatically on every push and pull request.
