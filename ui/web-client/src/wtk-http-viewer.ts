import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';
import { smartDecodeSelection } from './wapty-decoder-view.js';

interface ParsedHTTP {
  head: string;
  body: string;
  contentType: string;
  chunked: boolean;
}

function splitHTTPMessage(raw: string): ParsedHTTP {
  let sepIndex = raw.indexOf('\r\n\r\n');
  let sepLen = 4;
  if (sepIndex === -1) {
    sepIndex = raw.indexOf('\n\n');
    sepLen = 2;
  }
  const head = sepIndex === -1 ? raw : raw.slice(0, sepIndex);
  const body = sepIndex === -1 ? '' : raw.slice(sepIndex + sepLen);
  const ctMatch = head.match(/^content-type:\s*([^\r\n]+)/im);
  const chunked = /^transfer-encoding:[^\r\n]*\bchunked\b/im.test(head);
  return {
    head,
    body,
    contentType: ctMatch ? ctMatch[1].trim() : '',
    chunked,
  };
}

function dechunkBody(raw: string): string {
  const bytes = new TextEncoder().encode(raw);
  const chunks: Uint8Array[] = [];
  let pos = 0;

  while (pos < bytes.length) {
    let lineEnd = pos;
    while (lineEnd < bytes.length && bytes[lineEnd] !== 0x0a) {
      lineEnd += 1;
    }
    if (lineEnd >= bytes.length) return raw;

    const crEnd =
      lineEnd > pos && bytes[lineEnd - 1] === 0x0d ? lineEnd - 1 : lineEnd;
    const sizeLine = new TextDecoder().decode(bytes.subarray(pos, crEnd));
    const sizeHex = sizeLine.split(';')[0].trim();
    const size = parseInt(sizeHex, 16);
    if (Number.isNaN(size) || size < 0) return raw;

    pos = lineEnd + 1;
    if (size === 0) {
      const total = chunks.reduce((acc, c) => acc + c.length, 0);
      const merged = new Uint8Array(total);
      let offset = 0;
      for (const c of chunks) {
        merged.set(c, offset);
        offset += c.length;
      }
      return new TextDecoder().decode(merged);
    }

    if (pos + size > bytes.length) return raw;
    chunks.push(bytes.subarray(pos, pos + size));
    pos += size;
    if (pos + 1 < bytes.length && bytes[pos] === 0x0d && bytes[pos + 1] === 0x0a) {
      pos += 2;
    } else if (pos < bytes.length && bytes[pos] === 0x0a) {
      pos += 1;
    }
  }
  return raw;
}

function shellEscape(value: string): string {
  return `'${value.replace(/'/g, "'\\''")}'`;
}

export function buildCurlCommand(rawRequest: string, scheme = 'https'): string {
  if (!rawRequest.trim()) return '';
  const { head, body } = splitHTTPMessage(rawRequest);
  const lines = head.split(/\r?\n/);
  const requestLine = lines[0] || '';
  const [method = 'GET', target = '/'] = requestLine.split(' ');

  let host = '';
  const headers: string[] = [];
  for (let i = 1; i < lines.length; i += 1) {
    const line = lines[i];
    const colon = line.indexOf(':');
    if (colon === -1) continue;
    const name = line.slice(0, colon).trim();
    const val = line.slice(colon + 1).trim();
    if (name.toLowerCase() === 'host') {
      host = val;
    } else if (name.toLowerCase() !== 'content-length') {
      headers.push(`${name}: ${val}`);
    }
  }

  const url = target.startsWith('http://') || target.startsWith('https://')
    ? target
    : `${scheme || 'https'}://${host}${target}`;

  const parts = [`curl -i -s -k -X ${shellEscape(method)}`];
  for (const h of headers) {
    parts.push(`-H ${shellEscape(h)}`);
  }
  if (body.length > 0) {
    parts.push(`--data-binary ${shellEscape(body)}`);
  }
  parts.push(shellEscape(url));
  return parts.join(' \\\n  ');
}

function formatBody(body: string, contentType: string, chunked: boolean): string {
  if (!body) return '';
  const decoded = chunked ? dechunkBody(body) : body;
  const trimmed = decoded.trim();
  const looksJSON =
    contentType.toLowerCase().includes('json') ||
    ((trimmed.startsWith('{') && trimmed.endsWith('}')) ||
      (trimmed.startsWith('[') && trimmed.endsWith(']')));
  if (looksJSON) {
    try {
      return JSON.stringify(JSON.parse(trimmed), null, 2);
    } catch {
      return decoded;
    }
  }
  return decoded;
}

@customElement('wtk-http-viewer')
export class WTKHTTPViewer extends LitElement {
  @property({ type: String }) title = 'HTTP';

  @property({ type: String }) original = '';

  @property({ type: String }) edited = '';

  @property({ type: Boolean }) isEdited = false;

  @property({ type: String }) mode: 'request' | 'response' = 'request';

  @property({ type: String }) scheme = 'https';

  @property({ type: Boolean }) loading = false;

  @state() private variant: 'original' | 'edited' = 'original';

  @state() private viewMode: 'raw' | 'pretty' = 'pretty';

  @state() private wrapLines = true;

  @state() private copiedLabel = '';

  @state() private selectionDecoded: { format: string; decoded: string } | null =
    null;

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      background: #ffffff;
      box-sizing: border-box;
    }
    .toolbar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      padding: 6px 10px;
      background: #f5f7fa;
      border-bottom: 1px solid #dce1e7;
      flex-wrap: wrap;
    }
    .toolbar-left,
    .toolbar-right {
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .title {
      font-weight: 600;
      font-size: 13px;
      color: #1f2933;
      margin-right: 4px;
    }
    .badge {
      font-size: 11px;
      padding: 1px 6px;
      border-radius: 10px;
      background: #fff3cd;
      color: #7c5200;
      border: 1px solid #f0d58c;
      font-weight: 600;
    }
    button {
      font-size: 12px;
      padding: 3px 8px;
      border: 1px solid #cbd2d9;
      background: #ffffff;
      color: #1f2933;
      border-radius: 4px;
      cursor: pointer;
    }
    button:hover {
      background: #eef2f6;
    }
    button.active {
      background: #1f2933;
      color: #ffffff;
      border-color: #1f2933;
    }
    button:disabled {
      opacity: 0.5;
      cursor: default;
    }
    .content {
      flex: 1;
      min-height: 0;
      overflow: auto;
      padding: 10px 12px;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas,
        monospace;
      font-size: 12px;
      line-height: 1.45;
      background: #ffffff;
      color: #102a43;
    }
    pre {
      margin: 0;
      font-family: inherit;
    }
    pre.wrap {
      white-space: pre-wrap;
      word-break: break-word;
    }
    pre.nowrap {
      white-space: pre;
    }
    .section-label {
      font-family: sans-serif;
      font-size: 11px;
      font-weight: 600;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: #486581;
      margin: 0 0 4px 0;
    }
    .body-section {
      margin-top: 12px;
      padding-top: 10px;
      border-top: 1px dashed #d9e2ec;
    }
    .empty {
      color: #627d98;
      font-family: sans-serif;
      font-size: 13px;
      padding: 16px;
    }
    .decode-bar {
      padding: 6px 10px;
      background: #fff8e1;
      border-top: 1px solid #ffe082;
      font-size: 12px;
      color: #102a43;
      display: flex;
      align-items: flex-start;
      gap: 8px;
      max-height: 110px;
      overflow: auto;
    }
    .decode-bar pre {
      flex: 1;
      white-space: pre-wrap;
      word-break: break-word;
    }
  `;

  willUpdate(changedProperties: Map<string, unknown>) {
    if (changedProperties.has('isEdited') || changedProperties.has('original')) {
      this.variant = this.isEdited && this.edited ? 'edited' : 'original';
    }
  }

  private get _activeContent(): string {
    if (this.variant === 'edited' && this.isEdited) {
      return this.edited;
    }
    return this.original;
  }

  private async _copyText(text: string, label: string) {
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      this.copiedLabel = label;
      window.setTimeout(() => {
        if (this.copiedLabel === label) {
          this.copiedLabel = '';
        }
      }, 1500);
    } catch {
      this.copiedLabel = '';
    }
  }

  private _onSelection = () => {
    const sel = window.getSelection()?.toString() ?? '';
    this.selectionDecoded = smartDecodeSelection(sel);
  };

  render() {
    const raw = this._activeContent;
    const parsed = splitHTTPMessage(raw);
    const wrapClass = this.wrapLines ? 'wrap' : 'nowrap';

    return html`
      <div class="toolbar">
        <div class="toolbar-left">
          <span class="title">${this.title}</span>
          ${this.isEdited ? html`<span class="badge">Edited</span>` : ''}
          ${this.isEdited
            ? html`
                <button
                  type="button"
                  class="${this.variant === 'original' ? 'active' : ''}"
                  @click=${() => {
                    this.variant = 'original';
                  }}
                >
                  Original
                </button>
                <button
                  type="button"
                  class="${this.variant === 'edited' ? 'active' : ''}"
                  @click=${() => {
                    this.variant = 'edited';
                  }}
                >
                  Edited
                </button>
              `
            : ''}
        </div>
        <div class="toolbar-right">
          <button
            type="button"
            class="${this.viewMode === 'pretty' ? 'active' : ''}"
            @click=${() => {
              this.viewMode = 'pretty';
            }}
          >
            Pretty
          </button>
          <button
            type="button"
            class="${this.viewMode === 'raw' ? 'active' : ''}"
            @click=${() => {
              this.viewMode = 'raw';
            }}
          >
            Raw
          </button>
          <button
            type="button"
            class="${this.wrapLines ? 'active' : ''}"
            @click=${() => {
              this.wrapLines = !this.wrapLines;
            }}
          >
            Wrap
          </button>
          <button
            type="button"
            ?disabled=${!raw}
            @click=${() => this._copyText(raw, 'raw')}
          >
            ${this.copiedLabel === 'raw' ? 'Copied' : 'Copy'}
          </button>
          ${this.mode === 'request'
            ? html`
                <button
                  type="button"
                  ?disabled=${!raw}
                  @click=${() =>
                    this._copyText(buildCurlCommand(raw, this.scheme), 'curl')}
                >
                  ${this.copiedLabel === 'curl' ? 'Copied curl' : 'Copy curl'}
                </button>
              `
            : ''}
        </div>
      </div>
      <div class="content" @mouseup=${this._onSelection}>
        ${this.loading
          ? html`<div class="empty">Loading...</div>`
          : !raw
            ? html`<div class="empty">
                Select a request from history to inspect its
                ${this.mode}.
              </div>`
            : this.viewMode === 'raw'
              ? html`<pre class="${wrapClass}">${raw}</pre>`
              : html`
                  <div class="section-label">Headers</div>
                  <pre class="${wrapClass}">${parsed.head}</pre>
                  ${parsed.body
                    ? html`
                        <div class="body-section">
                          <div class="section-label">
                            Body${parsed.contentType
                              ? ` (${parsed.contentType})`
                              : ''}
                          </div>
                          <pre class="${wrapClass}">
${formatBody(parsed.body, parsed.contentType, parsed.chunked)}</pre
                          >
                        </div>
                      `
                    : ''}
                `}
      </div>
      ${this.selectionDecoded
        ? html`
            <div class="decode-bar">
              <strong>Decoded (${this.selectionDecoded.format}):</strong>
              <pre>${this.selectionDecoded.decoded}</pre>
              <button
                type="button"
                @click=${() => {
                  this.selectionDecoded = null;
                }}
              >
                ×
              </button>
            </div>
          `
        : ''}
    `;
  }
}
