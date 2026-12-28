import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import './wtk-divider.js';
import './wtk-table.js';

import type { Header, RowData, RowSelectDetail } from './wtk-table.js';
import { SSEController } from './model/api-client-sse.js';
import {
  WS_MESSAGES_PATH,
  WSListRequest,
  WSMessage,
} from './model/mvp6-api.js';

const WS_HEADERS: Header[] = [
  { Key: 'ID', Label: '#', Width: 60 },
  { Key: 'Time', Label: 'Time', Width: 96 },
  { Key: 'Direction', Label: 'Direction', Width: 130 },
  { Key: 'Host', Label: 'Host', Width: 200 },
  { Key: 'Path', Label: 'Path', Width: 180 },
  { Key: 'Opcode', Label: 'Opcode', Width: 86 },
  { Key: 'PayloadSize', Label: 'Bytes', Width: 76 },
  { Key: 'Preview', Label: 'Payload Preview', Width: 320 },
];

function formatTime(iso: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleTimeString();
}

function prettyPayload(payload: string, isBinary: boolean): string {
  if (!payload) return '';
  if (isBinary) return payload;
  const trimmed = payload.trim();
  if (
    (trimmed.startsWith('{') && trimmed.endsWith('}')) ||
    (trimmed.startsWith('[') && trimmed.endsWith(']'))
  ) {
    try {
      return JSON.stringify(JSON.parse(trimmed), null, 2);
    } catch {
      return payload;
    }
  }
  return payload;
}

@customElement('wapty-ws-view')
export class WaptyWSView extends LitElement {
  @property({ type: Boolean }) autoConnect = true;

  @state() private messages: WSMessage[] = [];

  @state() private hostFilter = '';

  @state() private dirFilter = '';

  @state() private selectedId: number | null = null;

  @state() private copiedPayload = false;

  private sse?: SSEController<WSMessage, WSListRequest>;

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
    .toolbar {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
      background: var(--wapty-surface, #ffffff);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      flex-wrap: wrap;
    }
    .toolbar input,
    .toolbar select {
      font-family: inherit;
      font-size: 13px;
      padding: 5px 9px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .status-pill {
      margin-left: auto;
      font-size: 12px;
      font-weight: 500;
      color: var(--wapty-text-muted, #475569);
      background: var(--wapty-surface-alt, #f8fafc);
      border: 1px solid var(--wapty-border, #e2e8f0);
      padding: 3px 10px;
      border-radius: 999px;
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
      background: var(--wapty-surface, #ffffff);
    }
    .detail-bar {
      padding: 6px 12px;
      background: var(--wapty-surface-alt, #f8fafc);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      font-size: 12px;
      font-weight: 600;
      color: var(--wapty-text-secondary, #334155);
      display: flex;
      align-items: center;
      gap: 10px;
      flex-wrap: wrap;
    }
    .dir-pill {
      font-size: 11px;
      font-weight: 700;
      padding: 1px 7px;
      border-radius: 4px;
      background: var(--wapty-pill-blue-bg, #dbeafe);
      color: var(--wapty-pill-blue-text, #1e40af);
    }
    .dir-pill.s2c {
      background: var(--wapty-pill-green-bg, #dcfce7);
      color: var(--wapty-pill-green-text, #166534);
    }
    button {
      font-family: inherit;
      font-size: 12px;
      font-weight: 600;
      padding: 4px 10px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
    }
    button:hover {
      background: var(--wapty-surface-hover, #f1f5f9);
    }
    .detail-spacer {
      flex: 1;
    }
    .detail-body {
      flex: 1;
      min-height: 0;
      overflow: auto;
      padding: 12px 14px;
      font-family: var(--wapty-font-mono, monospace);
      font-size: 12.5px;
      line-height: 1.5;
      margin: 0;
      white-space: pre-wrap;
      word-break: break-word;
    }
    .empty {
      padding: 20px 14px;
      color: var(--wapty-text-muted, #475569);
      font-size: 13px;
    }
  `;

  connectedCallback() {
    super.connectedCallback();
    if (!this.sse) {
      this.sse = new SSEController<WSMessage, WSListRequest>(
        this,
        '',
        WS_MESSAGES_PATH,
        {},
        {
          autoConnect: this.autoConnect,
          onValue: msg => {
            this.messages = [...this.messages, msg];
          },
        },
      );
      if (this.autoConnect) {
        this.sse.connect();
      }
    }
  }

  private get _filtered(): WSMessage[] {
    const h = this.hostFilter.trim().toLowerCase();
    return this.messages.filter(m => {
      if (h && !m.Host.toLowerCase().includes(h)) return false;
      if (this.dirFilter && m.Direction !== this.dirFilter) return false;
      return true;
    });
  }

  private get _selected(): WSMessage | null {
    if (this.selectedId === null) return null;
    return this.messages.find(m => m.ID === this.selectedId) ?? null;
  }

  private async _copyPayload(text: string) {
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      this.copiedPayload = true;
      window.setTimeout(() => {
        this.copiedPayload = false;
      }, 1500);
    } catch {
      this.copiedPayload = false;
    }
  }

  render() {
    const filtered = this._filtered;
    const rows: RowData[] = filtered.map(m => ({
      ID: m.ID,
      Time: formatTime(m.Timestamp),
      Direction: m.Direction,
      Host: m.Host,
      Path: m.Path,
      Opcode: m.Opcode,
      PayloadSize: m.PayloadSize,
      Preview: m.Payload.slice(0, 120),
    }));
    const sel = this._selected;

    return html`
      <div class="toolbar">
        <input
          type="text"
          aria-label="Filter WebSocket messages by host"
          placeholder="Filter host..."
          .value=${this.hostFilter}
          @input=${(e: Event) => {
            this.hostFilter = (e.target as HTMLInputElement).value;
          }}
        />
        <select
          aria-label="Filter WebSocket direction"
          .value=${this.dirFilter}
          @change=${(e: Event) => {
            this.dirFilter = (e.target as HTMLSelectElement).value;
          }}
        >
          <option value="">All directions</option>
          <option value="client->server">client → server</option>
          <option value="server->client">server → client</option>
        </select>
        ${this.hostFilter || this.dirFilter
          ? html`<button
              type="button"
              @click=${() => {
                this.hostFilter = '';
                this.dirFilter = '';
              }}
            >
              Clear
            </button>`
          : ''}
        <span class="status-pill">
          Frames: ${filtered.length} / ${this.messages.length}
        </span>
      </div>

      <div class="workspace">
        <wtk-divider direction="horizontal">
          <div slot="primary" class="pane">
            <wtk-table
              .headers=${WS_HEADERS}
              .rows=${rows}
              .selectedId=${this.selectedId}
              emptyMessage="No WebSocket frames captured yet. Proxied ws:// connections stream frames here live."
              @row-select=${(e: CustomEvent<RowSelectDetail>) => {
                this.selectedId = e.detail.id;
              }}
            ></wtk-table>
          </div>
          <div slot="secondary" class="pane">
            ${sel
              ? html`
                  <div class="detail-bar">
                    <span>#${sel.ID}</span>
                    <span
                      class="dir-pill ${sel.Direction === 'server->client'
                        ? 's2c'
                        : ''}"
                      >${sel.Direction === 'server->client'
                        ? 'server → client'
                        : 'client → server'}</span
                    >
                    <span>${sel.Host}${sel.Path}</span>
                    <span>${sel.Opcode} · ${sel.PayloadSize} B</span>
                    <span class="detail-spacer"></span>
                    <button
                      type="button"
                      @click=${() =>
                        this._copyPayload(
                          prettyPayload(sel.Payload, sel.IsBinary),
                        )}
                    >
                      ${this.copiedPayload ? 'Copied' : 'Copy Payload'}
                    </button>
                  </div>
                  <pre class="detail-body">
${prettyPayload(sel.Payload, sel.IsBinary)}</pre
                  >
                `
              : html`<div class="empty">
                  Select a WebSocket frame to inspect its full payload.
                </div>`}
          </div>
        </wtk-divider>
      </div>
    `;
  }
}
