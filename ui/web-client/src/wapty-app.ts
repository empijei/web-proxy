import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import './wtk-tabs.js';
import './wapty-history-view.js';
import './wapty-intercept-view.js';
import './wapty-repeater-view.js';
import './wapty-fuzzer-view.js';
import './wapty-findings-view.js';
import './wapty-sitemap-view.js';
import './wapty-scope-view.js';
import './wapty-rewrite-view.js';
import './wapty-decoder-view.js';
import './wapty-ai-view.js';
import type { TabData, WTKTabs } from './wtk-tabs.js';
import type { WaptyHistoryView } from './wapty-history-view.js';
import type { InterceptBadgeDetail } from './wapty-intercept-view.js';
import type { WaptyRepeaterView } from './wapty-repeater-view.js';
import type { WaptySitemapView } from './wapty-sitemap-view.js';
import type { ScopeChangeDetail, WaptyScopeView } from './wapty-scope-view.js';
import type { ScopeRule } from './model/scope-api.js';
import { CA_CERT_PATH } from './model/history-api.js';
import {
  EXPORT_HAR_PATH,
  EXPORT_REPORT_PATH,
  fetchSessionInfo,
} from './model/mvp5-api.js';

interface SendToRepeaterDetail {
  sourceRoundTripID?: number;
  scheme?: string;
  host?: string;
  rawRequest?: string;
  name?: string;
}

const HISTORY_TAB_INDEX = 0;
const REPEATER_TAB_INDEX = 2;
const SITEMAP_TAB_INDEX = 5;

@customElement('wapty-app')
export class WaptyApp extends LitElement {
  @property({ type: Boolean }) autoConnect = true;

  @state() private activeTabIndex = 0;

  @state() private pendingInterceptCount = 0;

  @state() private openFindingsCount = 0;

  @state() private interceptEnabled = false;

  @state() private projectName = 'default';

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
      gap: 12px;
      flex-wrap: wrap;
    }
    .brand-group {
      display: flex;
      align-items: center;
      gap: 10px;
    }
    .brand {
      font-size: 16px;
      font-weight: 700;
      letter-spacing: 0.03em;
      margin: 0;
    }
    .project-pill {
      font-size: 11px;
      font-weight: 600;
      padding: 2px 8px;
      border-radius: 10px;
      background: #243b53;
      color: #d9e2ec;
    }
    .intercept-pill {
      font-size: 11px;
      font-weight: 700;
      padding: 2px 8px;
      border-radius: 10px;
      background: #c62828;
      color: #ffffff;
    }
    .header-actions {
      display: flex;
      align-items: center;
      gap: 8px;
      flex-wrap: wrap;
    }
    .header-actions a {
      color: #d9e2ec;
      text-decoration: none;
      font-size: 12px;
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

  connectedCallback() {
    super.connectedCallback();
    if (this.autoConnect) {
      void this._loadSession();
    }
  }

  private async _loadSession() {
    try {
      const info = await fetchSessionInfo({});
      this.projectName = info.ProjectName || 'default';
    } catch {
      // ignore if offline in tests
    }
  }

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

  private _onScopeRefresh = () => {
    const tabsEl = this.shadowRoot?.querySelector('wtk-tabs') as WTKTabs | null;
    const scopeView = tabsEl?.shadowRoot?.querySelector(
      'wapty-scope-view',
    ) as WaptyScopeView | null;
    void scopeView?.refresh();
  };

  private _onTabChange = (e: CustomEvent<{ index: number }>) => {
    if (e.target !== this.shadowRoot?.querySelector('wtk-tabs')) {
      return;
    }
    this.activeTabIndex = e.detail.index;
    const tabsEl = this.shadowRoot?.querySelector('wtk-tabs') as WTKTabs | null;
    if (this.activeTabIndex === REPEATER_TAB_INDEX && this.autoConnect) {
      const repView = tabsEl?.shadowRoot?.querySelector(
        'wapty-repeater-view',
      ) as WaptyRepeaterView | null;
      void repView?.loadTabs();
    } else if (this.activeTabIndex === SITEMAP_TAB_INDEX && this.autoConnect) {
      const smView = tabsEl?.shadowRoot?.querySelector(
        'wapty-sitemap-view',
      ) as WaptySitemapView | null;
      void smView?.refresh();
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
        label: 'Fuzzer',
        content: () =>
          html`<wapty-fuzzer-view
            .autoLoad=${this.autoConnect}
          ></wapty-fuzzer-view>`,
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
        label: 'Site Map',
        content: () =>
          html`<wapty-sitemap-view
            .autoLoad=${this.autoConnect}
          ></wapty-sitemap-view>`,
      },
      {
        label: 'Target Scope',
        content: () =>
          html`<wapty-scope-view
            .autoLoad=${this.autoConnect}
          ></wapty-scope-view>`,
      },
      {
        label: 'Match & Replace',
        content: () =>
          html`<wapty-rewrite-view
            .autoLoad=${this.autoConnect}
          ></wapty-rewrite-view>`,
      },
      {
        label: 'Decoder',
        content: () => html`<wapty-decoder-view></wapty-decoder-view>`,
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
          <span class="project-pill">Project: ${this.projectName}</span>
          ${this.interceptEnabled
            ? html`<span class="intercept-pill">Intercept ON</span>`
            : ''}
        </div>
        <div class="header-actions">
          <a href="${EXPORT_HAR_PATH}" download="wapty-history.har"
            >Export HAR</a
          >
          <a href="${EXPORT_REPORT_PATH}" download="wapty-report.md"
            >Export Report (.md)</a
          >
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
          @scope-refresh=${this._onScopeRefresh}
          @send-to-repeater=${this._onSendToRepeater}
          @jump-to-history=${this._onJumpToHistory}
        ></wtk-tabs>
      </main>
    `;
  }
}
