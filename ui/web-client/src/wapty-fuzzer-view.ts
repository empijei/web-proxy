import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import './wtk-divider.js';
import './wtk-table.js';
import './wtk-http-editor.js';
import './wtk-http-viewer.js';

import type { Header, RowData, RowSelectDetail } from './wtk-table.js';
import {
  FUZZER_RUN_PATH,
  FuzzerResult,
  FuzzerRunRequest,
  FuzzerWordlistInfo,
  listFuzzerWordlists,
  startFuzzerRun,
} from './model/mvp5-api.js';

const FUZZ_HEADERS: Header[] = [
  { Key: 'ID', Label: '#', Width: 56 },
  { Key: 'Payload', Label: 'Payload', Width: 200 },
  { Key: 'StatusCode', Label: 'Status', Width: 76 },
  { Key: 'ResponseBytes', Label: 'Length', Width: 88 },
  { Key: 'LengthDelta', Label: 'Δ Len', Width: 78 },
  { Key: 'DurationMS', Label: 'Time (ms)', Width: 88 },
  { Key: 'Flag', Label: 'Diff', Width: 96 },
];

@customElement('wapty-fuzzer-view')
export class WaptyFuzzerView extends LitElement {
  @property({ type: Boolean }) autoLoad = true;

  @state() private scheme = 'http';

  @state() private host = '127.0.0.1';

  @state() private port = '';

  @state() private rawRequest =
    'GET /§path§ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n';

  @state() private payloadMode: 'custom' | 'wordlist' | 'numbers' = 'custom';

  @state() private customPayloads = 'admin\nhealth\napi/widgets';

  @state() private wordlist = 'common-paths';

  @state() private rangeStart = 1;

  @state() private rangeEnd = 10;

  @state() private concurrency = 5;

  @state() private maxRPS = 20;

  @state() private wordlists: FuzzerWordlistInfo[] = [];

  @state() private results: FuzzerResult[] = [];

  @state() private selectedIndex: number | null = null;

  @state() private running = false;

  @state() private errorMsg = '';

  private eventSource?: EventSource;

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      min-height: 0;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .bar {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
      background: var(--wapty-surface, #ffffff);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      flex-wrap: wrap;
      font-size: 13px;
    }
    .bar input,
    .bar select,
    .payload-bar input,
    .payload-bar select {
      font-family: inherit;
      font-size: 13px;
      padding: 5px 8px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .bar input.port,
    .payload-bar input.num {
      width: 72px;
    }
    button {
      font-family: inherit;
      font-size: 12.5px;
      padding: 5px 12px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface-alt, #f8fafc);
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
      font-weight: 600;
      transition: background 0.15s;
    }
    button:hover:not(:disabled) {
      background: var(--wapty-surface-hover, #f1f5f9);
    }
    button.primary {
      background: var(--wapty-accent, #1d4ed8);
      border-color: var(--wapty-accent, #1d4ed8);
      color: #ffffff;
    }
    button.primary:hover:not(:disabled) {
      background: var(--wapty-accent-hover, #1e40af);
    }
    button.danger {
      background: var(--wapty-surface, #ffffff);
      border-color: var(--wapty-danger-border, #fca5a5);
      color: var(--wapty-danger, #b91c1c);
    }
    button.danger:hover:not(:disabled) {
      background: var(--wapty-danger-bg, #fef2f2);
    }
    button:disabled {
      opacity: 0.45;
      cursor: default;
    }
    .stats-pill {
      margin-left: auto;
      font-size: 12px;
      font-weight: 600;
      padding: 3px 10px;
      border-radius: 999px;
      background: var(--wapty-surface-alt, #f8fafc);
      border: 1px solid var(--wapty-border, #e2e8f0);
      color: var(--wapty-text-secondary, #334155);
      font-variant-numeric: tabular-nums;
    }
    .payload-bar {
      display: flex;
      align-items: center;
      gap: 10px;
      padding: 8px 12px;
      background: var(--wapty-surface-alt, #f8fafc);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      flex-wrap: wrap;
      font-size: 12px;
    }
    .payload-bar label {
      display: inline-flex;
      align-items: center;
      gap: 5px;
      color: var(--wapty-text-secondary, #334155);
      font-weight: 500;
    }
    .payload-bar textarea {
      flex: 1 1 280px;
      height: 58px;
      font-family: var(--wapty-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
      font-size: 12px;
      padding: 6px 8px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      resize: vertical;
      box-sizing: border-box;
    }
    .error {
      padding: 6px 12px;
      background: var(--wapty-danger-bg, #fef2f2);
      color: var(--wapty-danger, #b91c1c);
      font-size: 12px;
      border-bottom: 1px solid var(--wapty-danger-border, #fca5a5);
    }
    .workspace {
      flex: 1;
      min-height: 0;
      width: 100%;
    }
    .pane {
      height: 100%;
      width: 100%;
      display: flex;
      flex-direction: column;
      min-height: 0;
    }
  `;

  loadTemplate(opts: {
    scheme?: string;
    host?: string;
    port?: number;
    rawRequest?: string;
  }) {
    if (opts.scheme) this.scheme = opts.scheme;
    if (opts.host) this.host = opts.host;
    this.port = opts.port && opts.port > 0 ? String(opts.port) : '';
    if (opts.rawRequest) this.rawRequest = opts.rawRequest;
  }

  connectedCallback() {
    super.connectedCallback();
    if (this.autoLoad) {
      void this._loadWordlists();
    }
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    this._stop();
  }

  private async _loadWordlists() {
    try {
      const res = await listFuzzerWordlists({});
      this.wordlists = res.Wordlists || [];
    } catch {
      // ignore if offline in tests
    }
  }

  private _stop() {
    if (this.eventSource) {
      this.eventSource.close();
      this.eventSource = undefined;
    }
    this.running = false;
  }

  private async _start() {
    this._stop();
    this.errorMsg = '';
    this.results = [];
    this.selectedIndex = null;

    const portNum = this.port.trim() ? parseInt(this.port.trim(), 10) : 0;
    const req: FuzzerRunRequest = {
      Scheme: this.scheme,
      Host: this.host.trim(),
      Port: Number.isNaN(portNum) ? 0 : portNum,
      RawRequest: this.rawRequest,
      Concurrency: this.concurrency,
      MaxRequestsPerSec: this.maxRPS,
    };

    if (this.payloadMode === 'custom') {
      req.Payloads = this.customPayloads
        .split(/\r?\n/)
        .map(s => s.trim())
        .filter(Boolean);
    } else if (this.payloadMode === 'wordlist') {
      req.Wordlist = this.wordlist;
    } else {
      req.Wordlist = 'numbers';
      req.RangeStart = this.rangeStart;
      req.RangeEnd = this.rangeEnd;
    }

    this.running = true;
    let runID: string;
    try {
      const started = await startFuzzerRun(req);
      runID = started.RunID;
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to start fuzzer run';
      this.running = false;
      return;
    }

    const url = new URL(FUZZER_RUN_PATH, window.location.origin);
    url.searchParams.set('srpc', JSON.stringify({ RunID: runID }));

    const es = new EventSource(url);
    this.eventSource = es;

    es.addEventListener('val', event => {
      try {
        const res = JSON.parse((event as MessageEvent).data) as FuzzerResult;
        this.results = [...this.results, res].sort((a, b) => a.Index - b.Index);
        if (this.results.length >= res.Total) {
          this._stop();
        }
      } catch {
        // ignore parse glitch
      }
    });
    es.addEventListener('err', event => {
      this.errorMsg = String((event as MessageEvent).data || 'Fuzzer error');
      this._stop();
    });
    es.onerror = () => {
      this._stop();
    };
  }

  private get _selectedResult(): FuzzerResult | null {
    if (this.selectedIndex === null) return null;
    return this.results.find(r => r.Index === this.selectedIndex) ?? null;
  }

  render() {
    const interestingCount = this.results.filter(r => r.Interesting).length;
    const totalExpected = this.results[0]?.Total ?? 0;
    const rows: RowData[] = this.results.map(r => ({
      ID: r.Index,
      Payload: r.Payload,
      StatusCode: r.Error ? 'ERR' : r.StatusCode,
      ResponseBytes: r.ResponseBytes,
      LengthDelta:
        r.LengthDelta > 0 ? `+${r.LengthDelta}` : String(r.LengthDelta),
      DurationMS: r.DurationMS,
      Flag: r.Error ? r.Error : r.Interesting ? 'Interesting' : '',
      _rowClass: r.Interesting ? 'highlight-yellow' : '',
    }));

    return html`
      <div class="bar">
        <select
          aria-label="Fuzzer scheme"
          .value=${this.scheme}
          @change=${(e: Event) => {
            this.scheme = (e.target as HTMLSelectElement).value;
          }}
        >
          <option value="https">https</option>
          <option value="http">http</option>
        </select>
        <input
          type="text"
          aria-label="Fuzzer host"
          placeholder="Host"
          .value=${this.host}
          @input=${(e: Event) => {
            this.host = (e.target as HTMLInputElement).value;
          }}
        />
        <input
          class="port"
          type="number"
          aria-label="Fuzzer port"
          placeholder="Port"
          .value=${this.port}
          @input=${(e: Event) => {
            this.port = (e.target as HTMLInputElement).value;
          }}
        />
        <button
          type="button"
          class="primary"
          ?disabled=${this.running}
          @click=${this._start}
        >
          ${this.running ? 'Fuzzing...' : 'Start Fuzz'}
        </button>
        <button
          type="button"
          class="danger"
          ?disabled=${!this.running}
          @click=${this._stop}
        >
          Stop
        </button>
        <button
          type="button"
          @click=${() => {
            this.rawRequest += '§payload§';
          }}
        >
          Insert §marker§
        </button>
        <span class="stats-pill">
          Results: ${this.results.length}${totalExpected > 0
            ? ` / ${totalExpected}`
            : ''}${interestingCount > 0 ? ` · ${interestingCount} interesting` : ''}
        </span>
      </div>

      <div class="payload-bar">
        <select
          aria-label="Payload source"
          .value=${this.payloadMode}
          @change=${(e: Event) => {
            this.payloadMode = (e.target as HTMLSelectElement).value as
              | 'custom'
              | 'wordlist'
              | 'numbers';
          }}
        >
          <option value="custom">Custom list</option>
          <option value="wordlist">Built-in wordlist</option>
          <option value="numbers">Number range</option>
        </select>

        ${this.payloadMode === 'custom'
          ? html`
              <textarea
                aria-label="Custom fuzz payloads"
                placeholder="One payload per line..."
                .value=${this.customPayloads}
                @input=${(e: Event) => {
                  this.customPayloads = (
                    e.target as HTMLTextAreaElement
                  ).value;
                }}
              ></textarea>
            `
          : this.payloadMode === 'wordlist'
            ? html`
                <select
                  aria-label="Built-in wordlist"
                  .value=${this.wordlist}
                  @change=${(e: Event) => {
                    this.wordlist = (e.target as HTMLSelectElement).value;
                  }}
                >
                  ${(this.wordlists.length > 0
                    ? this.wordlists
                    : [{ Name: 'common-paths', Count: 13 }]
                  ).map(
                    w =>
                      html`<option value="${w.Name}">
                        ${w.Name} (${w.Count})
                      </option>`,
                  )}
                </select>
              `
            : html`
                <input
                  class="num"
                  type="number"
                  aria-label="Range start"
                  .value=${String(this.rangeStart)}
                  @input=${(e: Event) => {
                    this.rangeStart = parseInt(
                      (e.target as HTMLInputElement).value,
                      10,
                    );
                  }}
                />
                <span>to</span>
                <input
                  class="num"
                  type="number"
                  aria-label="Range end"
                  .value=${String(this.rangeEnd)}
                  @input=${(e: Event) => {
                    this.rangeEnd = parseInt(
                      (e.target as HTMLInputElement).value,
                      10,
                    );
                  }}
                />
              `}
        <label>
          Workers:
          <input
            class="num"
            type="number"
            min="1"
            max="20"
            aria-label="Fuzzer concurrency"
            .value=${String(this.concurrency)}
            @input=${(e: Event) => {
              const v = parseInt((e.target as HTMLInputElement).value, 10);
              if (!Number.isNaN(v) && v > 0) this.concurrency = v;
            }}
          />
        </label>
        <label>
          Max RPS:
          <input
            class="num"
            type="number"
            min="1"
            max="500"
            aria-label="Fuzzer max requests per second"
            .value=${String(this.maxRPS)}
            @input=${(e: Event) => {
              const v = parseInt((e.target as HTMLInputElement).value, 10);
              if (!Number.isNaN(v) && v > 0) this.maxRPS = v;
            }}
          />
        </label>
      </div>

      ${this.errorMsg ? html`<div class="error">${this.errorMsg}</div>` : ''}

      <div class="workspace">
        <wtk-divider direction="horizontal">
          <div slot="primary" class="pane">
            <wtk-divider direction="vertical">
              <div slot="primary" class="pane">
                <wtk-http-editor
                  title="Fuzz Template (use §marker§)"
                  shortcutHint="Ctrl+Enter: Fuzz"
                  .original=${this.rawRequest}
                  .value=${this.rawRequest}
                  @value-change=${(e: CustomEvent<{ value: string }>) => {
                    this.rawRequest = e.detail.value;
                  }}
                  @editor-forward=${this._start}
                ></wtk-http-editor>
              </div>
              <div slot="secondary" class="pane">
                <wtk-table
                  .headers=${FUZZ_HEADERS}
                  .rows=${rows}
                  .selectedId=${this.selectedIndex}
                  emptyMessage="Place §marker§ in the template, pick payloads, and click Start Fuzz."
                  @row-select=${(e: CustomEvent<RowSelectDetail>) => {
                    this.selectedIndex = e.detail.id;
                  }}
                ></wtk-table>
              </div>
            </wtk-divider>
          </div>
          <div slot="secondary" class="pane">
            <wtk-http-viewer
              title="Selected Fuzz Response"
              mode="response"
              emptyText="Select a fuzz result row above to inspect its raw or pretty-printed response."
              .original=${this._selectedResult?.RawResponse ?? ''}
            ></wtk-http-viewer>
          </div>
        </wtk-divider>
      </div>
    `;
  }
}
