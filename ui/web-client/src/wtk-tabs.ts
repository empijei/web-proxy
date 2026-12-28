import { LitElement, html, css, TemplateResult } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

export type Renderer = () => TemplateResult;

export interface TabData {
  label: string;
  badge?: string | number;
  content: Renderer;
}

@customElement('wtk-tabs')
export class WTKTabs extends LitElement {
  @property({ attribute: false })
  tabs: TabData[] = [];

  @property({ type: Boolean })
  keepAlive = false;

  @property({ type: Boolean })
  addable = false;

  @property({ type: Boolean })
  closable = false;

  @property({ type: Boolean })
  renameable = false;

  @property({ type: Number })
  activeIndex = 0;

  @state()
  private renamingIndex: number | null = null;

  @state()
  private renameDraft = '';

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      font-family: var(--wapty-font-sans, sans-serif);
      border: 1px solid var(--wapty-border, #e2e8f0);
      border-radius: 6px;
      overflow: hidden;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }

    .tab-header {
      display: flex;
      align-items: center;
      background: var(--wapty-surface-alt, #f8fafc);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      flex: 0 0 auto;
      gap: 4px;
      padding: 0 6px;
    }

    .tab-bar {
      display: flex;
      align-items: stretch;
      overflow-x: auto;
      flex: 1 1 auto;
      min-width: 0;
      gap: 2px;
      scrollbar-width: thin;
    }

    .tab-button {
      padding: 9px 14px;
      cursor: pointer;
      border: none;
      border-bottom: 2px solid transparent;
      background: transparent;
      outline: none;
      transition: background 0.15s, color 0.15s, border-color 0.15s;
      font-family: inherit;
      font-size: 13px;
      font-weight: 600;
      color: var(--wapty-text-muted, #475569);
      display: inline-flex;
      align-items: center;
      gap: 6px;
      white-space: nowrap;
      border-radius: 4px 4px 0 0;
    }

    .tab-button:hover {
      background: var(--wapty-surface-hover, #f1f5f9);
      color: var(--wapty-text, #0f172a);
    }

    .tab-button:focus-visible {
      outline: 2px solid var(--wapty-accent, #1d4ed8);
      outline-offset: -2px;
    }

    .tab-button.active {
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      border-bottom: 2px solid var(--wapty-accent, #1d4ed8);
    }

    .tab-badge {
      font-size: 11px;
      font-weight: 700;
      padding: 1px 6px;
      border-radius: 999px;
      background: #dc2626;
      color: #ffffff;
      line-height: 1.3;
    }

    .tab-actions {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      padding: 4px 4px;
      flex: 0 0 auto;
    }

    .tab-action-btn {
      font-size: 12px;
      font-weight: 600;
      padding: 4px 9px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      border-radius: 5px;
      cursor: pointer;
      transition: background 0.15s;
    }

    .tab-action-btn:hover {
      background: var(--wapty-surface-hover, #f1f5f9);
    }

    .rename-input {
      font-size: 12px;
      padding: 4px 8px;
      border: 1px solid var(--wapty-accent, #1d4ed8);
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      border-radius: 4px;
      width: 150px;
      outline: none;
    }

    .tab-content {
      flex: 1;
      min-height: 0;
      display: flex;
      flex-direction: column;
      overflow: hidden;
      background: var(--wapty-surface, #ffffff);
    }

    .tab-content[hidden] {
      display: none;
    }
  `;

  willUpdate(changedProperties: Map<string, unknown>) {
    if (changedProperties.has('tabs') && this.tabs.length > 0) {
      if (this.activeIndex >= this.tabs.length) {
        this.activeIndex = this.tabs.length - 1;
      } else if (this.activeIndex < 0) {
        this.activeIndex = 0;
      }
    }
  }

  private _selectTab(index: number) {
    this.activeIndex = index;
    this.dispatchEvent(
      new CustomEvent<{ index: number }>('tab-change', {
        detail: { index },
        bubbles: true,
        composed: true,
      }),
    );
  }

  private _startRename(index: number) {
    if (!this.renameable || !this.tabs[index]) return;
    this.renamingIndex = index;
    this.renameDraft = this.tabs[index].label;
  }

  private _commitRename() {
    if (this.renamingIndex === null) return;
    const idx = this.renamingIndex;
    const label = this.renameDraft.trim();
    this.renamingIndex = null;
    if (label && this.tabs[idx] && label !== this.tabs[idx].label) {
      this.dispatchEvent(
        new CustomEvent<{ index: number; label: string }>('tab-rename', {
          detail: { index: idx, label },
          bubbles: true,
          composed: true,
        }),
      );
    }
  }

  private _onAdd() {
    this.dispatchEvent(
      new CustomEvent('tab-add', { bubbles: true, composed: true }),
    );
  }

  private _onCloseActive() {
    if (this.tabs.length === 0) return;
    this.dispatchEvent(
      new CustomEvent<{ index: number }>('tab-close', {
        detail: { index: this.activeIndex },
        bubbles: true,
        composed: true,
      }),
    );
  }

  render() {
    if (!this.tabs || this.tabs.length === 0) {
      return html`
        ${this.addable
          ? html`
              <div class="tab-header">
                <div class="tab-actions">
                  <button
                    type="button"
                    class="tab-action-btn"
                    aria-label="New tab"
                    @click=${this._onAdd}
                  >
                    + New Tab
                  </button>
                </div>
              </div>
            `
          : ''}
        <p>No tabs available.</p>
      `;
    }

    const showActions =
      this.addable ||
      this.closable ||
      (this.renameable && this.renamingIndex !== null);

    return html`
      <div class="tab-header">
        <div class="tab-bar" role="tablist">
          ${this.tabs.map(
            (tab, index) => html`
              <button
                class="tab-button ${this.activeIndex === index ? 'active' : ''}"
                role="tab"
                aria-selected="${this.activeIndex === index}"
                @click=${() => this._selectTab(index)}
                @dblclick=${() => this._startRename(index)}
              >
                <span>${tab.label}</span>
                ${tab.badge !== undefined && tab.badge !== '' && tab.badge !== 0
                  ? html`<span class="tab-badge">${tab.badge}</span>`
                  : ''}
              </button>
            `,
          )}
        </div>
        ${showActions
          ? html`
              <div class="tab-actions">
                ${this.renamingIndex !== null
                  ? html`
                      <input
                        class="rename-input"
                        type="text"
                        aria-label="Rename tab"
                        .value=${this.renameDraft}
                        @input=${(e: Event) => {
                          this.renameDraft = (
                            e.target as HTMLInputElement
                          ).value;
                        }}
                        @keydown=${(e: KeyboardEvent) => {
                          if (e.key === 'Enter') this._commitRename();
                          if (e.key === 'Escape') this.renamingIndex = null;
                        }}
                        @blur=${this._commitRename}
                      />
                    `
                  : ''}
                ${this.renameable && this.renamingIndex === null
                  ? html`
                      <button
                        type="button"
                        class="tab-action-btn"
                        aria-label="Rename active tab"
                        @click=${() => this._startRename(this.activeIndex)}
                      >
                        Rename
                      </button>
                    `
                  : ''}
                ${this.addable
                  ? html`
                      <button
                        type="button"
                        class="tab-action-btn"
                        aria-label="New tab"
                        @click=${this._onAdd}
                      >
                        +
                      </button>
                    `
                  : ''}
                ${this.closable
                  ? html`
                      <button
                        type="button"
                        class="tab-action-btn"
                        aria-label="Close active tab"
                        @click=${this._onCloseActive}
                      >
                        ×
                      </button>
                    `
                  : ''}
              </div>
            `
          : ''}
      </div>

      ${this.keepAlive
        ? this.tabs.map(
            (tab, index) => html`
              <div
                class="tab-content"
                role="tabpanel"
                ?hidden=${this.activeIndex !== index}
              >
                ${tab.content()}
              </div>
            `,
          )
        : html`
            <div class="tab-content" role="tabpanel">
              ${this.tabs[this.activeIndex]?.content()}
            </div>
          `}
    `;
  }
}
