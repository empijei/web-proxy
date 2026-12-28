import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

@customElement('wtk-http-editor')
export class WTKHTTPEditor extends LitElement {
  @property({ type: String }) title = 'HTTP Editor';

  @property({ type: String }) original = '';

  @property({ type: String }) value = '';

  @property({ type: Boolean }) disabled = false;

  @property({ type: String }) placeholder =
    'No intercepted message selected.';

  @state() private wrapLines = true;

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
    .shortcut-hint {
      font-size: 11px;
      color: #486581;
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
    button:hover:not(:disabled) {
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
    textarea {
      flex: 1;
      min-height: 0;
      width: 100%;
      box-sizing: border-box;
      border: none;
      outline: none;
      resize: none;
      padding: 10px 12px;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas,
        monospace;
      font-size: 12px;
      line-height: 1.45;
      color: #102a43;
      background: #ffffff;
    }
    textarea.nowrap {
      white-space: pre;
      overflow-x: auto;
    }
    textarea:disabled {
      background: #f8fafc;
      color: #627d98;
    }
  `;

  get isDirty(): boolean {
    return (
      this.value.replace(/\r\n/g, '\n') !== this.original.replace(/\r\n/g, '\n')
    );
  }

  private _emitValue(next: string) {
    this.value = next;
    this.dispatchEvent(
      new CustomEvent<{ value: string }>('value-change', {
        detail: { value: next },
        bubbles: true,
        composed: true,
      }),
    );
  }

  private _onInput(e: Event) {
    this._emitValue((e.target as HTMLTextAreaElement).value);
  }

  private _onKeyDown(e: KeyboardEvent) {
    if (this.disabled) return;
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
      e.preventDefault();
      this.dispatchEvent(
        new CustomEvent('editor-forward', { bubbles: true, composed: true }),
      );
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key === 'Backspace') {
      e.preventDefault();
      this.dispatchEvent(
        new CustomEvent('editor-drop', { bubbles: true, composed: true }),
      );
    }
  }

  private _revert() {
    this._emitValue(this.original);
  }

  private _formatJSONBody() {
    if (!this.value) return;
    const sep = this.value.includes('\r\n\r\n') ? '\r\n\r\n' : '\n\n';
    const idx = this.value.indexOf(sep);
    if (idx === -1) return;
    const head = this.value.slice(0, idx);
    const body = this.value.slice(idx + sep.length);
    try {
      const pretty = JSON.stringify(JSON.parse(body.trim()), null, 2);
      this._emitValue(`${head}${sep}${pretty}`);
    } catch {
      // Not valid JSON; leave unchanged.
    }
  }

  render() {
    return html`
      <div class="toolbar">
        <div class="toolbar-left">
          <span class="title">${this.title}</span>
          ${this.isDirty ? html`<span class="badge">Modified</span>` : ''}
        </div>
        <div class="toolbar-right">
          <span class="shortcut-hint">Ctrl+Enter: Forward</span>
          <button
            type="button"
            ?disabled=${this.disabled || !this.value}
            @click=${this._formatJSONBody}
          >
            Format JSON
          </button>
          <button
            type="button"
            ?disabled=${this.disabled || !this.isDirty}
            @click=${this._revert}
          >
            Revert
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
        </div>
      </div>
      <textarea
        class="${this.wrapLines ? '' : 'nowrap'}"
        aria-label="${this.title}"
        spellcheck="false"
        ?disabled=${this.disabled}
        .placeholder=${this.placeholder}
        .value=${this.value}
        @input=${this._onInput}
        @keydown=${this._onKeyDown}
      ></textarea>
    `;
  }
}
