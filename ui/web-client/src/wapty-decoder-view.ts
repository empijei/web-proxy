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
  return new Response(stream).text();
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

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      background: #ffffff;
      box-sizing: border-box;
      padding: 16px;
      gap: 12px;
      overflow: auto;
    }
    h2 {
      margin: 0;
      font-size: 16px;
      color: #102a43;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      gap: 6px;
    }
    button {
      font-size: 12px;
      padding: 5px 10px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #f0f4f8;
      color: #102a43;
      cursor: pointer;
      font-weight: 600;
    }
    button:hover {
      background: #d9e2ec;
    }
    textarea {
      width: 100%;
      min-height: 140px;
      box-sizing: border-box;
      padding: 10px;
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
      font-size: 13px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      color: #102a43;
    }
    .error {
      color: #b71c1c;
      font-size: 12px;
      font-weight: 600;
    }
  `;

  private async _run(fn: (s: string) => string | Promise<string>) {
    this.errorMsg = '';
    try {
      this.output = await fn(this.input);
    } catch (err) {
      this.errorMsg = err instanceof Error ? err.message : 'Transform failed';
    }
  }

  render() {
    return html`
      <h2>Decoder / Inspector</h2>
      <textarea
        aria-label="Decoder input"
        placeholder="Paste Base64, URL-encoded text, HTML entities, Hex, Gzip (Base64), or a JWT..."
        .value=${this.input}
        @input=${(e: Event) => {
          this.input = (e.target as HTMLTextAreaElement).value;
        }}
      ></textarea>

      <div class="actions">
        <button type="button" @click=${() => this._run(decodeBase64)}>
          Base64 Decode
        </button>
        <button type="button" @click=${() => this._run(encodeBase64)}>
          Base64 Encode
        </button>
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
        <button type="button" @click=${() => this._run(decodeHTML)}>
          HTML Decode
        </button>
        <button type="button" @click=${() => this._run(encodeHTML)}>
          HTML Encode
        </button>
        <button type="button" @click=${() => this._run(decodeHex)}>
          Hex Decode
        </button>
        <button type="button" @click=${() => this._run(encodeHex)}>
          Hex Encode
        </button>
        <button type="button" @click=${() => this._run(decodeJWT)}>
          Decode JWT
        </button>
        <button type="button" @click=${() => this._run(gzipCompressBase64)}>
          Gzip → Base64
        </button>
        <button type="button" @click=${() => this._run(gzipDecompressBase64)}>
          Base64 → Gunzip
        </button>
        <button
          type="button"
          @click=${() => {
            this.input = this.output;
          }}
        >
          Use Output as Input ↑
        </button>
      </div>

      ${this.errorMsg ? html`<div class="error">${this.errorMsg}</div>` : ''}

      <textarea
        aria-label="Decoder output"
        readonly
        placeholder="Decoded or encoded output..."
        .value=${this.output}
      ></textarea>
    `;
  }
}
