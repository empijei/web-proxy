import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import './wtk-tabs.js';
import './wapty-history-view.js';
import './wapty-intercept-view.js';
import './wapty-repeater-view.js';
import './wapty-findings-view.js';
import './wapty-scope-view.js';
import './wapty-ai-view.js';
import type { TabData, WTKTabs } from './wtk-tabs.js';
import type { WaptyHistoryView } from './wapty-history-view.js';
import type { InterceptBadgeDetail } from './wapty-intercept-view.js';
import type { WaptyRepeaterView } from './wapty-repeater-view.js';
import type { ScopeChangeDetail } from './wapty-scope-view.js';
import type { ScopeRule } from './model/scope-api.js';
import { CA_CERT_PATH } from './model/history-api.js';

interface SendToRepeaterDetail {
  sourceRoundTripID?: number;
  scheme?: string;
  host?: string;
  rawRequest?: string;
  name?: string;
}

const HISTORY_TAB_INDEX = 0;
const REPEATER_TAB_INDEX = 2;

@customElement('wapty-app')
export class WaptyApp extends LitElement {
  @property({ type: Boolean }) autoConnect = true;

  @state() private activeTabIndex = 0;

  @state() private pendingInterceptCount = 0;

  @state() private openFindingsCount = 0;

  @state() private interceptEnabled = false;

  @state() private scopeRules: ScopeRule[] = [];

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
    .brand-group {
      display: flex;
      align-items: center;
      gap: 12px;
    }
    .brand {
      font-size: 16px;
      font-weight: 700;
      letter-spacing: 0.03em;
      margin: 0;
    }
    .intercept-pill {
      font-size: 11px;
      font-weight: 700;
      padding: 2px 8px;
      border-radius: 10px;
      background: #c62828;
      color: #ffffff;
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

  private _onPendingCountChange = (e: CustomEvent<InterceptBadgeDetail>) => {
    this.pendingInterceptCount = e.detail.count;
    this.interceptEnabled = e.detail.enabled;
  };

  private _onFindingsCountChange = (e: CustomEvent<{ openCount: number }>) => {
    this.openFindingsCount = e.detail.openCount;
  };

  private _onScopeChange = (e: CustomEvent<ScopeChangeDetail>) => {
    this.scopeRules = e.detail.rules;
  };

  private _onTabChange = (e: CustomEvent<{ index: number }>) => {
    if (e.target !== this.shadowRoot?.querySelector('wtk-tabs')) {
      return;
    }
    this.activeTabIndex = e.detail.index;
    if (this.activeTabIndex === REPEATER_TAB_INDEX && this.autoConnect) {
      const tabsEl = this.shadowRoot?.querySelector(
        'wtk-tabs',
      ) as WTKTabs | null;
      const repView = tabsEl?.shadowRoot?.querySelector(
        'wapty-repeater-view',
      ) as WaptyRepeaterView | null;
      void repView?.loadTabs();
    }
  };

  private _onSendToRepeater = async (e: CustomEvent<SendToRepeaterDetail>) => {
    const d = e.detail;
    this.activeTabIndex = REPEATER_TAB_INDEX;
    await this.updateComplete;
    const tabsEl = this.shadowRoot?.querySelector('wtk-tabs') as WTKTabs | null;
    const repView = tabsEl?.shadowRoot?.querySelector(
      'wapty-repeater-view',
    ) as WaptyRepeaterView | null;
    if (repView) {
      await repView.openNewTab({
        SourceRoundTripID: d.sourceRoundTripID,
        Scheme: d.scheme,
        Host: d.host,
        RawRequest: d.rawRequest,
        Name: d.name,
      });
    }
  };

  private _onJumpToHistory = async (
    e: CustomEvent<{ roundTripID: number }>,
  ) => {
    this.activeTabIndex = HISTORY_TAB_INDEX;
    await this.updateComplete;
    const tabsEl = this.shadowRoot?.querySelector('wtk-tabs') as WTKTabs | null;
    const histView = tabsEl?.shadowRoot?.querySelector(
      'wapty-history-view',
    ) as WaptyHistoryView | null;
    if (histView) {
      await histView.selectEntryById(e.detail.roundTripID);
    }
  };

  render() {
    const tabs: TabData[] = [
      {
        label: 'HTTP History',
        content: () =>
          html`<wapty-history-view
            .autoConnect=${this.autoConnect}
            .scopeRules=${this.scopeRules}
          ></wapty-history-view>`,
      },
      {
        label: 'Intercept',
        badge: this.pendingInterceptCount || undefined,
        content: () =>
          html`<wapty-intercept-view
            .autoConnect=${this.autoConnect}
          ></wapty-intercept-view>`,
      },
      {
        label: 'Repeater',
        content: () =>
          html`<wapty-repeater-view
            .autoLoad=${this.autoConnect}
          ></wapty-repeater-view>`,
      },
      {
        label: 'Findings',
        badge: this.openFindingsCount || undefined,
        content: () =>
          html`<wapty-findings-view
            .autoConnect=${this.autoConnect}
          ></wapty-findings-view>`,
      },
      {
        label: 'Target Scope',
        content: () =>
          html`<wapty-scope-view
            .autoLoad=${this.autoConnect}
          ></wapty-scope-view>`,
      },
      {
        label: 'AI / MCP',
        content: () =>
          html`<wapty-ai-view .autoLoad=${this.autoConnect}></wapty-ai-view>`,
      },
    ];

    return html`
      <header>
        <div class="brand-group">
          <h1 class="brand">Wapty</h1>
          ${this.interceptEnabled
            ? html`<span class="intercept-pill">Intercept ON</span>`
            : ''}
        </div>
        <div class="header-actions">
          <a href="${CA_CERT_PATH}" download="wapty-ca.crt"
            >Download CA (.crt)</a
          >
        </div>
      </header>
      <main>
        <wtk-tabs
          .tabs=${tabs}
          .activeIndex=${this.activeTabIndex}
          .keepAlive=${true}
          @tab-change=${this._onTabChange}
          @pending-count-change=${this._onPendingCountChange}
          @findings-count-change=${this._onFindingsCountChange}
          @scope-change=${this._onScopeChange}
          @send-to-repeater=${this._onSendToRepeater}
          @jump-to-history=${this._onJumpToHistory}
        ></wtk-tabs>
      </main>
    `;
  }
}
