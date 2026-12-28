import { LitElement, html, css } from 'lit';
import { customElement, state } from 'lit/decorators.js';

export function encodeBase64(input: string): string {
  const bytes = new TextEncoder().encode(input);
  let bin = '';
  for (const b of bytes) {
    bin += String.fromCharCode(b);
  }
  return btoa(bin);
}

export function decodeBase64(input: string): string {
  const normalized = input.trim().replace(/-/g, '+').replace(/_/g, '/');
  const padLen = (4 - (normalized.length % 4)) % 4;
  const bin = atob(normalized + '='.repeat(padLen));
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i += 1) {
    bytes[i] = bin.charCodeAt(i);
  }
  return new TextDecoder().decode(bytes);
}

export function encodeHex(input: string): string {
  const bytes = new TextEncoder().encode(input);
  return Array.from(bytes)
    .map(b => b.toString(16).padStart(2, '0'))
    .join('');
}

export function decodeHex(input: string): string {
  const clean = input.replace(/[^0-9a-fA-F]/g, '');
  if (clean.length % 2 !== 0) {
    throw new Error('Hex input must have an even number of hex characters');
  }
  const bytes = new Uint8Array(clean.length / 2);
  for (let i = 0; i < bytes.length; i += 1) {
    bytes[i] = parseInt(clean.slice(i * 2, i * 2 + 2), 16);
  }
  return new TextDecoder().decode(bytes);
}

export function encodeHTML(input: string): string {
  return input
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

export function decodeHTML(input: string): string {
  return input
    .replace(/&#x([0-9a-fA-F]+);/g, (_, hex: string) =>
      String.fromCodePoint(parseInt(hex, 16)),
    )
    .replace(/&#(\d+);/g, (_, dec: string) =>
      String.fromCodePoint(parseInt(dec, 10)),
    )
    .replace(/&quot;/g, '"')
    .replace(/&apos;|&#39;/g, "'")
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&amp;/g, '&');
}

export function decodeJWT(token: string): string {
  const parts = token.trim().split('.');
  if (parts.length < 2 || parts.length > 3) {
    throw new Error('Expected 2 or 3 dot-separated JWT segments');
  }
  const header = JSON.parse(decodeBase64(parts[0]));
  const payload = JSON.parse(decodeBase64(parts[1]));
  return JSON.stringify(
    {
      header,
      payload,
      signature: parts[2] || '',
    },
    null,
    2,
  );
}

export async function gzipCompressBase64(input: string): Promise<string> {
  if (typeof CompressionStream === 'undefined') {
    throw new Error('CompressionStream not supported in this browser');
  }
  const stream = new Blob([input])
    .stream()
    .pipeThrough(new CompressionStream('gzip'));
  const buf = await new Response(stream).arrayBuffer();
  const bytes = new Uint8Array(buf);
  let bin = '';
  for (const b of bytes) {
    bin += String.fromCharCode(b);
  }
  return btoa(bin);
}

const MAX_DECODER_DECOMPRESSED_BYTES = 4 * 1024 * 1024;

export async function gzipDecompressBase64(input: string): Promise<string> {
  if (typeof DecompressionStream === 'undefined') {
    throw new Error('DecompressionStream not supported in this browser');
  }
  const bin = atob(input.trim());
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i += 1) {
    bytes[i] = bin.charCodeAt(i);
  }
  const stream = new Blob([bytes])
    .stream()
    .pipeThrough(new DecompressionStream('gzip'));
  const reader = stream.getReader();
  const chunks: Uint8Array[] = [];
  let total = 0;
  try {
    for (;;) {
      // eslint-disable-next-line no-await-in-loop
      const { done, value } = await reader.read();
      if (done) break;
      if (value) {
        if (total + value.byteLength > MAX_DECODER_DECOMPRESSED_BYTES) {
          await reader.cancel();
          throw new Error('Decompressed output exceeds 4 MiB limit');
        }
        chunks.push(value);
        total += value.byteLength;
      }
    }
  } finally {
    reader.releaseLock();
  }
  const merged = new Uint8Array(total);
  let offset = 0;
  for (const c of chunks) {
    merged.set(c, offset);
    offset += c.length;
  }
  return new TextDecoder().decode(merged);
}

export function smartDecodeSelection(
  raw: string,
): { format: string; decoded: string } | null {
  const s = raw.trim();
  if (!s || s.length > 8192) return null;

  // Check JWT first (three base64url segments).
  if (/^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*$/.test(s)) {
    try {
      return { format: 'JWT', decoded: decodeJWT(s) };
    } catch {
      // fall through
    }
  }
  // Check URL-encoded.
  if (/%[0-9A-Fa-f]{2}/.test(s)) {
    try {
      const dec = decodeURIComponent(s.replace(/\+/g, ' '));
      if (dec !== s) return { format: 'URL', decoded: dec };
    } catch {
      // fall through
    }
  }
  // Check Base64 (>= 8 chars, mostly printable output).
  if (s.length >= 8 && /^[A-Za-z0-9+/_=-]+$/.test(s)) {
    try {
      const dec = decodeBase64(s);
      if (dec && /^[\x20-\x7e\r\n\t]+$/.test(dec)) {
        return { format: 'Base64', decoded: dec };
      }
    } catch {
      // fall through
    }
  }
  // Check Hex (>= 6 even hex chars).
  if (s.length >= 6 && s.length % 2 === 0 && /^[0-9a-fA-F]+$/.test(s)) {
    try {
      const dec = decodeHex(s);
      if (dec && /^[\x20-\x7e\r\n\t]+$/.test(dec)) {
        return { format: 'Hex', decoded: dec };
      }
    } catch {
      // fall through
    }
  }
  return null;
}

@customElement('wapty-decoder-view')
export class WaptyDecoderView extends LitElement {
  @state() private input = '';

  @state() private output = '';

  @state() private errorMsg = '';

  @state() private detectedFormat = '';

  @state() private copied = false;

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      box-sizing: border-box;
      padding: 16px;
      gap: 12px;
      overflow: hidden;
    }
    .header {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
      gap: 12px;
      flex: 0 0 auto;
    }
    h2 {
      margin: 0;
      font-size: 16px;
      color: var(--wapty-text, #0f172a);
    }
    .subtitle {
      font-size: 12.5px;
      color: var(--wapty-text-muted, #475569);
    }
    .box {
      flex: 1 1 0;
      min-height: 120px;
      display: flex;
      flex-direction: column;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 6px;
      overflow: hidden;
      background: var(--wapty-surface, #ffffff);
    }
    .box-bar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 6px 10px;
      background: var(--wapty-surface-alt, #f8fafc);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      font-size: 11.5px;
      font-weight: 600;
      color: var(--wapty-text-muted, #475569);
      text-transform: uppercase;
      letter-spacing: 0.04em;
    }
    .box-bar-right {
      display: flex;
      align-items: center;
      gap: 8px;
      text-transform: none;
      letter-spacing: 0;
      font-weight: 500;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 6px;
      flex: 0 0 auto;
    }
    .action-group {
      display: inline-flex;
      gap: 4px;
      padding-right: 8px;
      margin-right: 2px;
      border-right: 1px solid var(--wapty-border, #e2e8f0);
    }
    .action-group:last-child {
      border-right: none;
      padding-right: 0;
    }
    button {
      font-family: inherit;
      font-size: 12px;
      padding: 5px 10px;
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
    button:disabled {
      opacity: 0.45;
      cursor: default;
    }
    .mini-btn {
      font-size: 11.5px;
      padding: 2px 8px;
    }
    .detected-pill {
      padding: 1px 7px;
      border-radius: 999px;
      font-size: 11px;
      font-weight: 600;
      background: var(--wapty-pill-blue-bg, #dbeafe);
      color: var(--wapty-pill-blue-text, #1e40af);
    }
    textarea {
      flex: 1;
      min-height: 0;
      width: 100%;
      box-sizing: border-box;
      padding: 10px 12px;
      font-family: var(--wapty-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
      font-size: 13px;
      line-height: 1.5;
      border: none;
      outline: none;
      resize: none;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .error {
      color: var(--wapty-danger, #b91c1c);
      background: var(--wapty-danger-bg, #fef2f2);
      border: 1px solid var(--wapty-danger-border, #fca5a5);
      border-radius: 5px;
      padding: 6px 10px;
      font-size: 12px;
      font-weight: 600;
      flex: 0 0 auto;
    }
  `;

  private async _run(fn: (s: string) => string | Promise<string>) {
    this.errorMsg = '';
    this.detectedFormat = '';
    try {
      this.output = await fn(this.input);
    } catch (err) {
      this.errorMsg = err instanceof Error ? err.message : 'Transform failed';
    }
  }

  private async _smartDecode() {
    this.errorMsg = '';
    this.detectedFormat = '';
    const trimmed = this.input.trim();
    if (!trimmed) {
      this.output = '';
      return;
    }

    const match = smartDecodeSelection(trimmed);
    if (match) {
      this.output = match.decoded;
      this.detectedFormat = match.format;
      return;
    }

    if (
      /&(?:#x[0-9a-fA-F]+|#\d+|amp|lt|gt|quot|apos);/.test(trimmed)
    ) {
      const dec = decodeHTML(trimmed);
      if (dec !== trimmed) {
        this.output = dec;
        this.detectedFormat = 'HTML';
        return;
      }
    }

    if (trimmed.startsWith('H4sI')) {
      try {
        this.output = await gzipDecompressBase64(trimmed);
        this.detectedFormat = 'Gzip (Base64)';
        return;
      } catch {
        // fall through
      }
    }

    this.errorMsg =
      'Could not auto-detect encoding (try selecting a specific transform).';
  }

  private async _copyOutput() {
    if (!this.output) return;
    try {
      await navigator.clipboard.writeText(this.output);
      this.copied = true;
      window.setTimeout(() => {
        this.copied = false;
      }, 1500);
    } catch {
      this.copied = false;
    }
  }

  render() {
    const inBytes = new TextEncoder().encode(this.input).length;
    const outBytes = new TextEncoder().encode(this.output).length;

    return html`
      <div class="header">
        <h2>Decoder / Inspector</h2>
        <span class="subtitle"
          >Client-side Base64, URL, HTML, Hex, Gzip &amp; JWT transforms</span
        >
      </div>

      <div class="box">
        <div class="box-bar">
          <span>Input</span>
          <div class="box-bar-right">
            <span>${this.input.length} chars · ${inBytes} B</span>
            <button
              type="button"
              class="mini-btn"
              ?disabled=${!this.input}
              @click=${() => {
                this.input = '';
                this.output = '';
                this.errorMsg = '';
                this.detectedFormat = '';
              }}
            >
              Clear
            </button>
          </div>
        </div>
        <textarea
          aria-label="Decoder input"
          placeholder="Paste Base64, URL-encoded text, HTML entities, Hex, Gzip (Base64), or a JWT..."
          .value=${this.input}
          @input=${(e: Event) => {
            this.input = (e.target as HTMLTextAreaElement).value;
          }}
        ></textarea>
      </div>

      <div class="actions">
        <div class="action-group">
          <button
            type="button"
            class="primary"
            ?disabled=${!this.input.trim()}
            @click=${this._smartDecode}
          >
            Smart Decode
          </button>
        </div>
        <div class="action-group">
          <button type="button" @click=${() => this._run(decodeBase64)}>
            Base64 Decode
          </button>
          <button type="button" @click=${() => this._run(encodeBase64)}>
            Base64 Encode
          </button>
        </div>
        <div class="action-group">
          <button
            type="button"
            @click=${() =>
              this._run(s => decodeURIComponent(s.replace(/\+/g, ' ')))}
          >
            URL Decode
          </button>
          <button type="button" @click=${() => this._run(encodeURIComponent)}>
            URL Encode
          </button>
        </div>
        <div class="action-group">
          <button type="button" @click=${() => this._run(decodeHTML)}>
            HTML Decode
          </button>
          <button type="button" @click=${() => this._run(encodeHTML)}>
            HTML Encode
          </button>
        </div>
        <div class="action-group">
          <button type="button" @click=${() => this._run(decodeHex)}>
            Hex Decode
          </button>
          <button type="button" @click=${() => this._run(encodeHex)}>
            Hex Encode
          </button>
        </div>
        <div class="action-group">
          <button type="button" @click=${() => this._run(decodeJWT)}>
            Decode JWT
          </button>
          <button type="button" @click=${() => this._run(gzipCompressBase64)}>
            Gzip → Base64
          </button>
          <button type="button" @click=${() => this._run(gzipDecompressBase64)}>
            Base64 → Gunzip
          </button>
        </div>
        <div class="action-group">
          <button
            type="button"
            ?disabled=${!this.output}
            @click=${() => {
              this.input = this.output;
            }}
          >
            Use Output as Input ↑
          </button>
        </div>
      </div>

      ${this.errorMsg ? html`<div class="error">${this.errorMsg}</div>` : ''}

      <div class="box">
        <div class="box-bar">
          <span>Output</span>
          <div class="box-bar-right">
            ${this.detectedFormat
              ? html`<span class="detected-pill"
                  >Detected: ${this.detectedFormat}</span
                >`
              : ''}
            <span>${this.output.length} chars · ${outBytes} B</span>
            <button
              type="button"
              class="mini-btn"
              ?disabled=${!this.output}
              @click=${this._copyOutput}
            >
              ${this.copied ? 'Copied' : 'Copy Output'}
            </button>
          </div>
        </div>
        <textarea
          aria-label="Decoder output"
          readonly
          placeholder="Decoded or encoded output..."
          .value=${this.output}
        ></textarea>
      </div>
    `;
  }
}
