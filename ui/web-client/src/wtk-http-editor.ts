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

  @property({ type: String }) shortcutHint = 'Ctrl+Enter: Forward';

  @state() private wrapLines = true;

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
    .shortcut-hint {
      font-size: 11px;
      color: var(--wapty-text-muted, #475569);
      padding: 2px 6px;
      border-radius: 4px;
      background: var(--wapty-surface, #ffffff);
      border: 1px solid var(--wapty-border, #e2e8f0);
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
    textarea {
      flex: 1;
      min-height: 0;
      width: 100%;
      box-sizing: border-box;
      border: none;
      outline: none;
      resize: none;
      padding: 12px 14px;
      font-family: var(--wapty-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
      font-size: 12.5px;
      line-height: 1.55;
      color: var(--wapty-text, #0f172a);
      background: var(--wapty-surface, #ffffff);
      tab-size: 2;
    }
    textarea.nowrap {
      white-space: pre;
      overflow-x: auto;
    }
    textarea:disabled {
      background: var(--wapty-surface-alt, #f8fafc);
      color: var(--wapty-text-muted, #475569);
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
          ${this.shortcutHint
            ? html`<span class="shortcut-hint">${this.shortcutHint}</span>`
            : ''}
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
