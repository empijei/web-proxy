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

  @state()
  private activeIndex = 0;

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      font-family: sans-serif;
      border: 1px solid #ddd;
      border-radius: 8px;
      overflow: hidden;
    }

    .tab-bar {
      display: flex;
      background: #f4f4f4;
      border-bottom: 1px solid #ddd;
      flex: 0 0 auto;
    }

    .tab-button {
      padding: 10px 18px;
      cursor: pointer;
      border: none;
      background: none;
      outline: none;
      transition: background 0.2s;
      font-weight: bold;
      color: #555;
      display: inline-flex;
      align-items: center;
      gap: 6px;
    }

    .tab-button:hover {
      background: #e0e0e0;
    }

    .tab-button.active {
      background: white;
      color: #000b0f;
      border-bottom: 2px solid #000b0f;
    }

    .tab-badge {
      font-size: 11px;
      font-weight: 700;
      padding: 1px 6px;
      border-radius: 10px;
      background: #d32f2f;
      color: #ffffff;
    }

    .tab-content {
      flex: 1;
      min-height: 0;
      display: flex;
      flex-direction: column;
      overflow: auto;
      animation: fadeIn 0.1s ease;
    }

    .tab-content[hidden] {
      display: none;
    }

    @keyframes fadeIn {
      from {
        opacity: 0;
      }
      to {
        opacity: 1;
      }
    }
  `;

  render() {
    if (!this.tabs || this.tabs.length === 0) {
      return html`<p>No tabs available.</p>`;
    }

    return html`
      <div class="tab-bar" role="tablist">
        ${this.tabs.map(
          (tab, index) => html`
            <button
              class="tab-button ${this.activeIndex === index ? 'active' : ''}"
              role="tab"
              aria-selected="${this.activeIndex === index}"
              @click="${() => {
                this.activeIndex = index;
              }}"
            >
              <span>${tab.label}</span>
              ${tab.badge !== undefined && tab.badge !== '' && tab.badge !== 0
                ? html`<span class="tab-badge">${tab.badge}</span>`
                : ''}
            </button>
          `,
        )}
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
