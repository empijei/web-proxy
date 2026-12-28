import { LitElement, html, css } from 'lit';
import { customElement, property } from 'lit/decorators.js';

import './wtk-tabs.js';
import './wapty-history-view.js';
import type { TabData } from './wtk-tabs.js';
import { CA_CERT_PATH } from './model/history-api.js';

@customElement('wapty-app')
export class WaptyApp extends LitElement {
  @property({ type: Boolean }) autoConnect = true;

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100vh;
      width: 100%;
      box-sizing: border-box;
    }
    header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 8px 16px;
      background: #102a43;
      color: #ffffff;
    }
    .brand {
      font-size: 16px;
      font-weight: 700;
      letter-spacing: 0.03em;
      margin: 0;
    }
    .header-actions a {
      color: #d9e2ec;
      text-decoration: none;
      font-size: 13px;
      padding: 4px 10px;
      border: 1px solid #486581;
      border-radius: 4px;
    }
    .header-actions a:hover {
      background: #243b53;
      color: #ffffff;
    }
    main {
      flex: 1;
      min-height: 0;
      display: flex;
      flex-direction: column;
    }
    wtk-tabs {
      flex: 1;
      min-height: 0;
      border-radius: 0;
      border: none;
    }
  `;

  render() {
    const tabs: TabData[] = [
      {
        label: 'HTTP History',
        content: () =>
          html`<wapty-history-view
            .autoConnect=${this.autoConnect}
          ></wapty-history-view>`,
      },
    ];

    return html`
      <header>
        <h1 class="brand">Wapty</h1>
        <div class="header-actions">
          <a href="${CA_CERT_PATH}" download="wapty-ca.crt"
            >Download CA (.crt)</a
          >
        </div>
      </header>
      <main>
        <wtk-tabs .tabs=${tabs}></wtk-tabs>
      </main>
    `;
  }
}
