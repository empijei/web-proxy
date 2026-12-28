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

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(2)} MB`;
}

function formatBody(
  body: string,
  contentType: string,
  chunked: boolean,
): { text: string; isJSON: boolean; byteLength: number } {
  if (!body) return { text: '', isJSON: false, byteLength: 0 };
  const decoded = chunked ? dechunkBody(body) : body;
  const byteLength = new TextEncoder().encode(decoded).length;
  const trimmed = decoded.trim();
  const looksJSON =
    contentType.toLowerCase().includes('json') ||
    (trimmed.startsWith('{') && trimmed.endsWith('}')) ||
    (trimmed.startsWith('[') && trimmed.endsWith(']'));
  if (looksJSON) {
    try {
      return {
        text: JSON.stringify(JSON.parse(trimmed), null, 2),
        isJSON: true,
        byteLength,
      };
    } catch {
      return { text: decoded, isJSON: false, byteLength };
    }
  }
  return { text: decoded, isJSON: false, byteLength };
}

function renderHighlightedHeaders(head: string) {
  const lines = head.split(/\r?\n/);
  return lines.map((line, i) => {
    const suffix = i < lines.length - 1 ? '\n' : '';
    if (i === 0) {
      return html`<span class="hl-startline">${line}</span>${suffix}`;
    }
    const colon = line.indexOf(':');
    if (colon === -1) {
      return html`${line}${suffix}`;
    }
    const name = line.slice(0, colon);
    const rest = line.slice(colon);
    return html`<span class="hl-key">${name}</span>${rest}${suffix}`;
  });
}

function renderHighlightedJSON(prettyJSON: string) {
  // Keep large JSON payloads fast without thousands of DOM nodes.
  if (prettyJSON.length > 65536) {
    return prettyJSON;
  }
  const tokenRe =
    /("(?:\\u[0-9a-fA-F]{4}|\\[^u]|[^\\"])*"(\s*:)?|\b(?:true|false|null)\b|-?\d+(?:\.\d*)?(?:[eE][+-]?\d+)?)/g;
  const parts: unknown[] = [];
  let lastIndex = 0;
  let match = tokenRe.exec(prettyJSON);
  while (match !== null) {
    if (match.index > lastIndex) {
      parts.push(prettyJSON.slice(lastIndex, match.index));
    }
    const tok = match[0];
    if (tok.startsWith('"')) {
      if (match[2]) {
        const colonIdx = tok.lastIndexOf(':');
        parts.push(
          html`<span class="hl-key">${tok.slice(0, colonIdx)}</span>${tok.slice(
              colonIdx,
            )}`,
        );
      } else {
        parts.push(html`<span class="hl-str">${tok}</span>`);
      }
    } else if (/^(?:true|false|null)$/.test(tok)) {
      parts.push(html`<span class="hl-bool">${tok}</span>`);
    } else {
      parts.push(html`<span class="hl-num">${tok}</span>`);
    }
    lastIndex = tokenRe.lastIndex;
    match = tokenRe.exec(prettyJSON);
  }
  if (lastIndex < prettyJSON.length) {
    parts.push(prettyJSON.slice(lastIndex));
  }
  return parts;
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

  @property({ type: String }) emptyText = '';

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
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      box-sizing: border-box;
    }
    .toolbar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      padding: 6px 12px;
      background: var(--wapty-surface-alt, #f8fafc);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      flex-wrap: wrap;
      flex: 0 0 auto;
    }
    .toolbar-left,
    .toolbar-right {
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .title {
      font-weight: 600;
      font-size: 12px;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: var(--wapty-text-secondary, #334155);
      margin-right: 4px;
    }
    .badge {
      font-size: 11px;
      padding: 1px 7px;
      border-radius: 999px;
      background: var(--wapty-warn-bg, #fffbeb);
      color: var(--wapty-warn, #b45309);
      border: 1px solid #fcd34d;
      font-weight: 600;
    }
    button {
      font-size: 12px;
      font-weight: 500;
      padding: 3px 9px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      border-radius: 5px;
      cursor: pointer;
      transition: background 0.15s;
    }
    button:hover:not(:disabled) {
      background: var(--wapty-surface-hover, #f1f5f9);
    }
    button.active {
      background: var(--wapty-text, #0f172a);
      color: var(--wapty-surface, #ffffff);
      border-color: var(--wapty-text, #0f172a);
    }
    button:disabled {
      opacity: 0.45;
      cursor: default;
    }
    .content {
      flex: 1;
      min-height: 0;
      overflow: auto;
      padding: 12px 14px;
      font-family: var(--wapty-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
      font-size: 12.5px;
      line-height: 1.55;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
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
    .hl-startline {
      font-weight: 700;
      color: var(--wapty-http-method, #1d4ed8);
    }
    .hl-key {
      font-weight: 600;
      color: var(--wapty-http-key, #4338ca);
    }
    .hl-str {
      color: var(--wapty-http-string, #047857);
    }
    .hl-num {
      color: var(--wapty-http-number, #b45309);
    }
    .hl-bool {
      color: var(--wapty-http-bool, #7e22ce);
      font-weight: 600;
    }
    .section-label {
      font-family: var(--wapty-font-sans, sans-serif);
      font-size: 10.5px;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.05em;
      color: var(--wapty-text-muted, #475569);
      margin: 0 0 6px 0;
    }
    .body-section {
      margin-top: 14px;
      padding-top: 12px;
      border-top: 1px dashed var(--wapty-border-strong, #cbd5e1);
    }
    .empty {
      color: var(--wapty-text-muted, #475569);
      font-family: var(--wapty-font-sans, sans-serif);
      font-size: 13px;
      padding: 20px 12px;
    }
    .decode-bar {
      padding: 8px 12px;
      background: var(--wapty-warn-bg, #fffbeb);
      border-top: 1px solid #fcd34d;
      font-size: 12px;
      color: var(--wapty-text, #0f172a);
      display: flex;
      align-items: flex-start;
      gap: 8px;
      max-height: 120px;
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
    const formattedBody = formatBody(
      parsed.body,
      parsed.contentType,
      parsed.chunked,
    );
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
                ${this.emptyText ||
                `Select a request from history to inspect its ${this.mode}.`}
              </div>`
            : this.viewMode === 'raw'
              ? html`<pre class="${wrapClass}">${raw}</pre>`
              : html`
                  <div class="section-label">Headers</div>
                  <pre class="${wrapClass}">
${renderHighlightedHeaders(parsed.head)}</pre
                  >
                  ${parsed.body
                    ? html`
                        <div class="body-section">
                          <div class="section-label">
                            Body${parsed.contentType
                              ? ` · ${parsed.contentType}`
                              : ''} · ${formatBytes(formattedBody.byteLength)}
                          </div>
                          <pre class="${wrapClass}">
${formattedBody.isJSON
                              ? renderHighlightedJSON(formattedBody.text)
                              : formattedBody.text}</pre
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
                @click=${() =>
                  this._copyText(
                    this.selectionDecoded?.decoded ?? '',
                    'decoded',
                  )}
              >
                ${this.copiedLabel === 'decoded' ? 'Copied' : 'Copy'}
              </button>
              <button
                type="button"
                aria-label="Close decoded preview"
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
