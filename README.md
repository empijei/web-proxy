# Wapty

**Wapty** is a lightweight, self-contained MITM HTTP/HTTPS & WebSocket web security proxy (inspired by Burp Suite) built for **humans** and **AI-assisted workflows** sharing the exact same live traffic, SQLite history, Repeater, Fuzzer, and Findings.

- **Single self-contained binary**: Vanilla Go backend (`net/http`, SQLite via `modernc.org/sqlite` + `sqlc`, typed JSON/SSE RPC via [`srpc`](https://github.com/empijei/srpc)) with an embedded Lit 3 + TypeScript Web UI (no frontend framework).
- **Zero-friction browser setup**: Built-in `wapty browser` launcher opens an isolated Chrome profile pre-wired with the proxy and CA SPKI pin — no OS certificate store edits required.
- **First-class AI collaboration**: Built-in Model Context Protocol (MCP) server (Streamable HTTP at `/mcp` and stdio bridge via `wapty mcp`) with 13 context-efficient tools, a JSON-capable CLI, live UI sync, and explicit safety guardrails.

---

## 60-Second Quick Start

### 1. Build `wapty`

Requires **Go 1.27+** and **Node.js 20+**:

```bash
go tool mage build
```

This builds the embedded Web UI (if needed) and compiles the binary to `./bin/wapty` (or run `go tool mage install` to install `wapty` into `GOBIN` / `GOPATH/bin`).

### 2. Start the proxy & Web UI

```bash
./bin/wapty
```

Wapty starts:
- **MITM Proxy**: `http://127.0.0.1:8989`
- **Web UI, API & MCP**: `http://127.0.0.1:8080`
- **Data directory**: `~/.wapty` (CA cert/key + SQLite project DBs)

### 3. Open a pre-configured browser (easiest)

In a second terminal, launch an isolated Chrome/Chromium window wired to Wapty's proxy and CA automatically:

```bash
./bin/wapty browser https://your-target.example
```

> **Tip**: You can also click **Browser Cmd** in the Web UI header (`http://127.0.0.1:8080`) to copy the exact Chrome launch command with your CA's SPKI hash, or run `./bin/wapty browser -dry-run` to preview it.

<details>
<summary>Alternative: Manual browser / <code>curl</code> proxy &amp; CA setup</summary>

1. Point your browser's HTTP/HTTPS proxy to **`127.0.0.1:8989`**.
2. Download the Wapty Root CA certificate from **`http://127.0.0.1:8080/ca.crt`** (or click **Download CA (.crt)** in the header, or visit **`http://wapty/ca.crt`** through the proxy).
3. Import `wapty-ca.crt` into your browser's Authorities/Root CA trust store.

Quick `curl` test:

```bash
curl -s http://127.0.0.1:8080/ca.crt -o /tmp/wapty-ca.crt
curl -x http://127.0.0.1:8989 --cacert /tmp/wapty-ca.crt https://example.com
```

</details>

Open **`http://127.0.0.1:8080`** — every request streams live into **HTTP History**.

---

## Using Wapty as a Human Tester

The Web UI (`http://127.0.0.1:8080`) includes a persistent **Dark / Light** theme toggle, live **Project** switcher (`+ Project` creates an isolated `<name>.wapty.db` without restarting `wapty`), one-click **Export HAR** / **Export Report (.md)** / **Download CA (.crt)** / **Browser Cmd** buttons, and 11 focused tabs:

| Tab | What you use it for |
| --- | --- |
| **HTTP History** | Watch live traffic stream in via SSE; filter by host, method, status, full-text SQLite query, **In-scope only**, **Hide static** (on by default — hides images, CSS, audio, video, and fonts while keeping JavaScript and APIs visible), **Agent only**, or **Annotated**. Inspect Pretty (syntax-highlighted HTTP/JSON, auto-decompressed `gzip`/`deflate`, inline `image/*` preview), **Raw**, **Hex**, or **Diff** (Original vs. Edited). Select encoded text for instant inline decode, or **Compare** any two requests side by side. |
| **Intercept** | Toggle live interception ON/OFF for requests and/or responses, add conditional breakpoint rules, edit raw HTTP in place (with automatic `Content-Length` repair), **Forward**, **Drop**, **Forward All**, or **Send to Repeater**. |
| **Repeater** | Multi-tab manual request crafting & replay with target bar (`scheme://host:port`), redirect toggle, **Log to History** (`wapty:repeater`), **Send to Fuzzer**, and Back/Forward send history per tab. |
| **Fuzzer** | Parameterized `§marker§` sweeps using custom lists, built-in wordlists (`common-paths`, `sqli-basic`, `xss-basic`, `auth-bypass`), or number ranges with concurrency/RPS limits, live SSE results, and automatic baseline status/length diff highlighting (`Interesting`). |
| **Findings** | Track vulnerabilities logged by you or your AI agent with severity/status filters, one-click **Inspect `#ID`** jumps back to History evidence, and **Send to Repeater** for verification. |
| **Site Map** | Aggregated Host → Path tree with observed methods, status codes, hit counts, and query parameters — plus one-click **+ Include Host**, **− Exclude Host**, **+ Scope**, and **Inspect**. |
| **Target Scope** | Ordered Include/Exclude rules (scheme, host glob such as `*.example.com` or regex `re:...`, path prefix), **Record in-scope traffic only** toggle, and **Skip storing static media & CSS** toggle (on by default so images, CSS, audio, video, and fonts aren't stored in SQLite unless opted in). |
| **Match & Replace** | Persistent ordered literal/regex rewrite rules for request/response headers and bodies, plus one-click presets (*Strip CSP*, *Strip HSTS*, *Inject Header*). |
| **Decoder** | Client-side Base64, URL, HTML entities, Hex, Gzip (Base64), and JWT decoding/encoding with live byte counts, **Copy Output**, and **Use Output as Input** chaining. |
| **WebSockets** | Live capture and inspection of proxied `ws://` frames (`client → server` and `server → client`) with host/direction filters and pretty JSON/hex payload display. |
| **AI / MCP** | Copyable MCP endpoint URL & client config snippets, plus live agent safety guardrails. |

### Everyday Shortcuts & Tips

- **Right-click any row in HTTP History** for instant actions: *Send to Repeater*, *Send to Fuzzer*, *Select as Compare Base / Compare with `#N`*, *Include/Exclude Host in Scope*, *Copy URL*, *Copy as `curl`*, and *Highlight*.
- **Keyboard shortcuts**:
  - `ArrowUp` / `ArrowDown` in any table: step through rows while inspecting requests/responses.
  - `Ctrl+Enter` / `Cmd+Enter` in HTTP editors: **Forward** (Intercept), **Send** (Repeater), or **Start Fuzz** (Fuzzer).
  - `Ctrl+Shift+Backspace` in Intercept editor: **Drop** the selected message.
- **Live project isolation**: Switch engagements anytime from the **Project** dropdown in the top bar (or pass `-project acme-audit` on startup). Each project lives in its own `<data-dir>/<name>.wapty.db` SQLite file.

---

## Using Wapty with an AI Agent (Human + AI Workflow)

Wapty is built so **you drive the browser and judgment** while an AI agent (Antigravity, Claude Code, Cursor, Codex, Gemini CLI, or custom scripts) inspects the same traffic, spots patterns, runs bounded tests, stages Repeater tabs, and logs Findings — all updating your Web UI in real time.

### Step 1: Lock Down Scope & Guardrails (30 seconds)

Before connecting an agent to a real engagement:
1. Browse the target briefly through Wapty, open **Site Map**, and click **+ Include Host** on your authorized target(s).
2. Open the **AI / MCP** tab and review the guardrails:
   - **Enforce Target Scope** *(on by default)* — blocks agent `replay_request` and `fuzz_request` calls to any out-of-scope host.
   - **Max agent requests / minute** *(default 60)* — caps active agent throughput.
   - **Hold agent mutating requests in Intercept queue** *(optional)* — pauses agent `POST`/`PUT`/`PATCH`/`DELETE` requests in your **Intercept** tab so you can inspect and click **Forward** or **Drop** before they hit the server.
   - **Header Kill Switch**: Click the **AI: Active / AI: Read-Only** pill in the top header at any time to immediately freeze all active agent requests while still letting the agent read History and annotate findings.

### Step 2: Connect Your AI Client via MCP

Wapty exposes **both** Streamable HTTP and a stdio bridge — pick whichever your AI client prefers.

#### Option A: Streamable HTTP (Recommended)

Point any Streamable-HTTP MCP client directly at:

```text
http://127.0.0.1:8080/mcp
```

For **Claude Code**:

```bash
claude mcp add --transport http wapty http://127.0.0.1:8080/mcp
```

#### Option B: Stdio Bridge (`wapty mcp`)

For MCP clients using `mcpServers` JSON config (Antigravity, Claude Desktop, Cursor, Codex, Gemini CLI):

```json
{
  "mcpServers": {
    "wapty": {
      "command": "/absolute/path/to/wapty",
      "args": ["mcp", "-ui", "http://127.0.0.1:8080"]
    }
  }
}
```

> **Using `-auth-token`?** Pass `-token <secret>` (or set `WAPTY_AUTH_TOKEN=<secret>` in the client `env`) for stdio, or send `Authorization: Bearer <secret>` for Streamable HTTP.

### Step 3: Practical Human + AI Prompts

Once connected, browse the app normally in Chrome and ask your AI assistant things like:

- **Attack-surface triage**:
  > *"Call `get_sitemap` and summarize the interesting API endpoints, auth mechanisms, and query parameters we've seen so far. Annotate any state-changing or ID-based endpoints in History."*
- **Authorization / IDOR comparison**:
  > *"Look at the `/api/orders` requests in History, replay request `#14` with the session header from request `#22`, then call `diff_entries` on the two responses. If it leaks data, log a finding and stage a Repeater tab for me to verify."*
- **Bounded boundary / path fuzzing**:
  > *"Use `fuzz_request` on the `/api/v1/§path§` endpoint with the `common-paths` wordlist and report any interesting status or length deltas."*
- **Session-wide token swap**:
  > *"Add a Match & Replace rule via `add_rewrite_rule` to replace expired `Authorization` headers with my new token while I test."*
- **Reporting**:
  > *"Review all confirmed findings and open annotations, make sure each finding has evidence `RoundTripID`s attached, and let me know when it's ready to export."*
  Then click **Export Report (.md)** in the header (or run `wapty export report > report.md`).

Every agent action shows up live in your Web UI:
- Agent-sent requests appear in **HTTP History** tagged with `agent:<name>`.
- Agent tags, notes, and row highlights appear live in **HTTP History**.
- Agent-created tabs appear in **Repeater** ready for you to tweak and send.
- Agent-reported issues appear in **Findings** with clickable **Inspect `#ID`** evidence links.

### Available MCP Tools (13)

| Tool | Category | Purpose |
| --- | --- | --- |
| `get_sitemap` | Read | Compact summary of observed hosts, paths, methods, status codes, and query parameters |
| `search_history` | Read | Filter history by scope, host, method, status, tag, or substring with bounded results |
| `get_entry` | Read | Fetch a `RoundTripID` with context-safe controls (`headers_only`, `max_body_bytes`, `original`/`edited`) |
| `diff_entries` | Read | Compare two `RoundTripID`s server-side and return compact status, header, and unified body diffs |
| `list_scope` | Read | List Target Scope rules and recording settings |
| `list_findings` | Read | List human- and agent-reported findings (filterable by severity/status) |
| `list_rewrite_rules` | Read | List configured Match & Replace rules |
| `annotate_entry` | Collab | Attach tags, notes, and highlight colors to a History `RoundTripID` (live UI update) |
| `send_to_repeater` | Collab | Create a pre-populated Repeater tab in the Web UI for human inspection |
| `report_finding` | Collab | Record a finding linked to concrete evidence `RoundTripID`s (live UI update) |
| `replay_request` | Active (guarded) | Replay a historical or crafted request with overrides; logged under `agent:<name>` |
| `fuzz_request` | Active (guarded) | Run a bounded, scope-locked `§marker§` fuzz sweep in a single tool call |
| `add_rewrite_rule` | Active (guarded) | Add an ordered Match & Replace rule for request/response headers or bodies |

---

## Server Flags & Security

```bash
./bin/wapty \
  -proxy-addr 127.0.0.1:8989 \
  -ui-addr    127.0.0.1:8080 \
  -data-dir   ~/.wapty \
  -project    default \
  -auth-token "" \
  -dev-ui-dir ""
```

| Flag | Default | Description |
| --- | --- | --- |
| `-proxy-addr` | `127.0.0.1:8989` | Listen address for the MITM HTTP/HTTPS & WebSocket proxy |
| `-ui-addr` | `127.0.0.1:8080` | Listen address for the Web UI, `srpc` API, `/mcp`, and `/ca.crt` |
| `-data-dir` | `~/.wapty` | Directory for CA certificate/key and SQLite project databases |
| `-project` | `default` | Initial project DB (`default` → `history.db`; custom `<name>` → `<name>.wapty.db`); switchable live from the Web UI |
| `-auth-token` | `$WAPTY_AUTH_TOKEN` | Optional bearer token protecting `/api/*` and `/mcp` (recommended whenever `-ui-addr` binds beyond `127.0.0.1`) |
| `-dev-ui-dir` | *(empty)* | Serve Web UI files from disk instead of embedded assets |

---

## Scriptable CLI Reference

Every CLI subcommand talks to a running Wapty instance (default `-ui http://127.0.0.1:8080`) and supports `--json` for shell pipelines and non-MCP scripts:

```bash
# Launch an isolated Chrome profile pre-configured for Wapty
wapty browser https://target.example
wapty browser -dry-run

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

# Export history (HAR 1.2) or Findings (Markdown report with HTTP excerpts)
wapty export har    > session.har
wapty export report > report.md

# Run the MCP stdio bridge (optional -token or WAPTY_AUTH_TOKEN)
wapty mcp -ui http://127.0.0.1:8080
```

---

## Development & Testing

Common workflows are defined in the root [`magefile.go`](magefile.go) (invoked via `go tool mage`, pinned in `go.mod`) and verified automatically in [GitHub Actions](.github/workflows/ci.yml):

```bash
# List all available targets
go tool mage -l

# Build embedded Web UI + ./bin/wapty binary (also default for `go tool mage`)
go tool mage build

# Build embedded Web UI + install wapty into GOBIN / GOPATH/bin
go tool mage install

# Run Go unit & integration tests (with -race) + go vet
go tool mage test:go

# Run golangci-lint
go tool mage lint

# Run Lit web component & axe-core accessibility tests in Chrome
go tool mage test:ui

# Run Playwright full-stack browser E2E suite against the compiled wapty binary
go tool mage test:e2e

# Run everything (Go + Lit + Playwright E2E)
go tool mage test

# Regenerate sqlc Go code after editing SQL schemas/queries
go tool mage generate
```

For rapid frontend iteration, run `go tool mage ui` (or watch in `ui/web-client/`) and launch Wapty with `-dev-ui-dir ui/web-client/dist` so UI changes reload without rebuilding the Go binary.
