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
import './wapty-ws-view.js';
import type { TabData, WTKTabs } from './wtk-tabs.js';
import type { WaptyHistoryView } from './wapty-history-view.js';
import type { InterceptBadgeDetail } from './wapty-intercept-view.js';
import type { WaptyRepeaterView } from './wapty-repeater-view.js';
import type { WaptyFuzzerView } from './wapty-fuzzer-view.js';
import type { WaptySitemapView } from './wapty-sitemap-view.js';
import type { ScopeChangeDetail, WaptyScopeView } from './wapty-scope-view.js';
import type { ScopeRule } from './model/scope-api.js';
import { CA_CERT_PATH } from './model/history-api.js';
import {
  initAuthTokenFromURL,
  loginWithToken,
  logoutSession,
  onAuthRequired,
} from './model/api-client.js';
import {
  EXPORT_HAR_PATH,
  EXPORT_REPORT_PATH,
  fetchSessionInfo,
} from './model/mvp5-api.js';
import { switchProjectSession } from './model/mvp6-api.js';
import {
  AgentGuardrails,
  getAgentGuardrails,
  setAgentGuardrails,
} from './model/collab-api.js';

interface SendToRepeaterDetail {
  sourceRoundTripID?: number;
  scheme?: string;
  host?: string;
  rawRequest?: string;
  name?: string;
}

interface SendToFuzzerDetail {
  scheme?: string;
  host?: string;
  port?: number;
  rawRequest?: string;
}

const HISTORY_TAB_INDEX = 0;
const REPEATER_TAB_INDEX = 2;
const FUZZER_TAB_INDEX = 3;
const SITEMAP_TAB_INDEX = 5;

@customElement('wapty-app')
export class WaptyApp extends LitElement {
  @property({ type: Boolean }) autoConnect = true;

  @state() private activeTabIndex = 0;

  @state() private pendingInterceptCount = 0;

  @state() private openFindingsCount = 0;

  @state() private interceptEnabled = false;

  @state() private projectName = 'default';

  @state() private projects: string[] = ['default'];

  @state() private proxyAddr = '127.0.0.1:8989';

  @state() private caSPKIHash = '';

  @state() private copiedBrowserCmd = false;

  @state() private agentGuardrails: AgentGuardrails | null = null;

  @state() private scopeRules: ScopeRule[] = [];

  @state() private theme: 'light' | 'dark' = 'light';

  @state() private authRequired = false;

  @state() private authEnabled = false;

  @state() private authTokenInput = '';

  @state() private authError = '';

  @state() private creatingProject = false;

  @state() private newProjectInput = '';

  @state() private appError = '';

  private _unsubAuth?: () => void;

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100vh;
      width: 100%;
      box-sizing: border-box;
      background: var(--wapty-bg, #f1f5f9);
      color: var(--wapty-text, #0f172a);
    }
    header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 8px 16px;
      background: var(--wapty-header-bg, #0f172a);
      border-bottom: 1px solid var(--wapty-header-border, #1e293b);
      color: var(--wapty-header-text, #f8fafc);
      gap: 12px;
      flex-wrap: wrap;
    }
    .brand-group {
      display: flex;
      align-items: center;
      gap: 10px;
    }
    .brand-logo {
      display: inline-flex;
      align-items: center;
      gap: 8px;
    }
    .brand-icon {
      width: 22px;
      height: 22px;
      color: #60a5fa;
      flex: 0 0 auto;
    }
    .brand {
      font-size: 16px;
      font-weight: 700;
      letter-spacing: 0.02em;
      margin: 0;
    }
    .project-select {
      font-family: inherit;
      font-size: 11.5px;
      font-weight: 600;
      padding: 3px 8px;
      border-radius: 5px;
      background: rgba(148, 163, 184, 0.16);
      border: 1px solid rgba(148, 163, 184, 0.3);
      color: #f8fafc;
      cursor: pointer;
    }
    .project-select option {
      background: #0f172a;
      color: #f8fafc;
    }
    .mini-header-btn {
      font-family: inherit;
      font-size: 11px;
      font-weight: 600;
      padding: 3px 8px;
      border-radius: 5px;
      background: rgba(148, 163, 184, 0.14);
      border: 1px solid rgba(148, 163, 184, 0.28);
      color: #e2e8f0;
      cursor: pointer;
    }
    .mini-header-btn:hover {
      background: rgba(255, 255, 255, 0.16);
    }
    .new-project-form {
      display: inline-flex;
      align-items: center;
      gap: 4px;
    }
    .new-project-input {
      font-family: inherit;
      font-size: 11.5px;
      padding: 3px 7px;
      width: 130px;
      border-radius: 5px;
      background: rgba(15, 23, 42, 0.75);
      border: 1px solid rgba(148, 163, 184, 0.45);
      color: #f8fafc;
    }
    .new-project-input::placeholder {
      color: #94a3b8;
    }
    .app-error-bar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 10px;
      padding: 6px 16px;
      background: var(--wapty-danger-bg, #fef2f2);
      border-bottom: 1px solid var(--wapty-danger-border, #fca5a5);
      color: var(--wapty-danger, #b91c1c);
      font-size: 12.5px;
    }
    .app-error-bar button {
      font-family: inherit;
      font-size: 11.5px;
      padding: 2px 8px;
      border-radius: 4px;
      border: 1px solid var(--wapty-danger-border, #fca5a5);
      background: transparent;
      color: inherit;
      cursor: pointer;
    }
    .ai-pill {
      font-family: inherit;
      font-size: 11px;
      font-weight: 700;
      padding: 3px 9px;
      border-radius: 999px;
      border: 1px solid rgba(74, 222, 128, 0.45);
      background: rgba(22, 163, 74, 0.22);
      color: #bbf7d0;
      cursor: pointer;
    }
    .ai-pill.readonly {
      border-color: rgba(251, 191, 36, 0.5);
      background: rgba(217, 119, 6, 0.25);
      color: #fde68a;
    }
    .intercept-pill {
      font-size: 11px;
      font-weight: 700;
      padding: 2px 9px;
      border-radius: 999px;
      background: #dc2626;
      color: #ffffff;
      letter-spacing: 0.02em;
    }
    .header-actions {
      display: flex;
      align-items: center;
      gap: 6px;
      flex-wrap: wrap;
    }
    .header-actions a,
    .header-actions button {
      color: #e2e8f0;
      background: rgba(255, 255, 255, 0.06);
      text-decoration: none;
      font-family: inherit;
      font-size: 12px;
      font-weight: 500;
      padding: 5px 10px;
      border: 1px solid rgba(148, 163, 184, 0.3);
      border-radius: 5px;
      cursor: pointer;
      transition: background 0.15s, border-color 0.15s, color 0.15s;
    }
    .header-actions a:hover,
    .header-actions button:hover {
      background: rgba(255, 255, 255, 0.14);
      border-color: rgba(148, 163, 184, 0.55);
      color: #ffffff;
    }
    .auth-bar {
      display: flex;
      align-items: center;
      gap: 10px;
      padding: 8px 16px;
      background: var(--wapty-warning-bg, #fef3c7);
      border-bottom: 1px solid var(--wapty-warning-border, #f59e0b);
      color: var(--wapty-warning-text, #78350f);
      font-size: 13px;
      flex-wrap: wrap;
    }
    .auth-bar input {
      font-family: var(--wapty-font-mono, monospace);
      font-size: 12.5px;
      padding: 4px 8px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      min-width: 220px;
    }
    .auth-bar button {
      font-family: inherit;
      font-size: 12.5px;
      font-weight: 600;
      padding: 4px 12px;
      border-radius: 5px;
      border: 1px solid var(--wapty-accent, #1d4ed8);
      background: var(--wapty-accent, #1d4ed8);
      color: #ffffff;
      cursor: pointer;
    }
    .auth-error {
      color: var(--wapty-danger, #b91c1c);
      font-weight: 600;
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

  private _onWindowKeyDown = (e: KeyboardEvent) => {
    if (!e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    if (e.key >= '1' && e.key <= '9') {
      const idx = parseInt(e.key, 10) - 1;
      e.preventDefault();
      this._activateTab(idx);
    }
  };

  connectedCallback() {
    super.connectedCallback();
    window.addEventListener('keydown', this._onWindowKeyDown);
    this._unsubAuth = onAuthRequired(() => {
      this.authRequired = true;
    });
    try {
      const saved = window.localStorage.getItem('wapty-theme');
      if (saved === 'dark' || saved === 'light') {
        this.theme = saved;
        document.documentElement.dataset.theme = saved;
      }
    } catch {
      // ignore storage errors
    }
    if (this.autoConnect) {
      void initAuthTokenFromURL().then(loggedIn => {
        if (loggedIn) {
          window.location.reload();
          return;
        }
        void this._loadSession();
      });
    }
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    window.removeEventListener('keydown', this._onWindowKeyDown);
    this._unsubAuth?.();
    this._unsubAuth = undefined;
  }

  protected override updated(changed: Map<PropertyKey, unknown>) {
    if (changed.has('projectName') || changed.has('projects')) {
      const sel = this.shadowRoot?.querySelector(
        '.project-select',
      ) as HTMLSelectElement | null;
      if (sel && sel.value !== this.projectName) {
        sel.value = this.projectName;
      }
    }
  }

  private async _submitAuthToken(e: Event) {
    e.preventDefault();
    const token = this.authTokenInput.trim();
    if (!token) return;
    this.authError = '';
    try {
      await loginWithToken(token);
      this.authRequired = false;
      this.authTokenInput = '';
      window.location.reload();
    } catch (err) {
      this.authError =
        err instanceof Error ? err.message : 'Authentication failed';
    }
  }

  private _toggleTheme() {
    this.theme = this.theme === 'dark' ? 'light' : 'dark';
    document.documentElement.dataset.theme = this.theme;
    try {
      window.localStorage.setItem('wapty-theme', this.theme);
    } catch {
      // ignore storage errors
    }
  }

  private async _loadSession() {
    try {
      const info = await fetchSessionInfo({});
      this.projectName = info.ProjectName || 'default';
      this.projects =
        info.Projects && info.Projects.length > 0
          ? info.Projects
          : [this.projectName];
      if (!this.projects.includes(this.projectName)) {
        this.projects = [...this.projects, this.projectName].sort();
      }
      if (info.ProxyAddr) this.proxyAddr = info.ProxyAddr;
      if (info.CASPKIHash) this.caSPKIHash = info.CASPKIHash;
      this.authEnabled = Boolean(info.AuthRequired);
    } catch {
      // ignore if offline in tests
    }
    try {
      this.agentGuardrails = await getAgentGuardrails({});
    } catch {
      // ignore
    }
  }

  private async _switchProject(name: string) {
    const trimmed = name.trim();
    if (!trimmed || trimmed === this.projectName) return;
    this.appError = '';
    try {
      await switchProjectSession({ ProjectName: trimmed });
      window.location.reload();
    } catch (err) {
      this.appError =
        err instanceof Error ? err.message : 'Failed to switch project';
    }
  }

  private _openNewProjectForm() {
    this.creatingProject = true;
    this.newProjectInput = '';
    this.appError = '';
    void this.updateComplete.then(() => {
      const input = this.shadowRoot?.querySelector(
        '.new-project-input',
      ) as HTMLInputElement | null;
      input?.focus();
    });
  }

  private async _submitNewProject(e: Event) {
    e.preventDefault();
    const name = this.newProjectInput.trim();
    if (!name) return;
    this.creatingProject = false;
    this.newProjectInput = '';
    await this._switchProject(name);
  }

  private async _toggleAIReadOnly() {
    if (!this.agentGuardrails) return;
    this.appError = '';
    try {
      this.agentGuardrails = await setAgentGuardrails({
        ...this.agentGuardrails,
        ActiveRequestsEnabled: !this.agentGuardrails.ActiveRequestsEnabled,
      });
    } catch (err) {
      this.appError =
        err instanceof Error ? err.message : 'Failed to update AI guardrails';
    }
  }

  private async _lockSession() {
    try {
      await logoutSession();
    } finally {
      window.location.reload();
    }
  }

  private async _copyBrowserCmd() {
    const quote = (v: string) => `'${v.replace(/'/g, "'\\''")}'`;
    const parts = [
      'google-chrome',
      quote(`--proxy-server=http://${this.proxyAddr}`),
      this.caSPKIHash
        ? quote(`--ignore-certificate-errors-spki-list=${this.caSPKIHash}`)
        : '',
      '--user-data-dir="$(mktemp -d /tmp/wapty-chrome.XXXXXX)"',
      '--no-first-run',
      '--no-default-browser-check',
      quote(window.location.origin),
    ].filter(Boolean);
    try {
      await navigator.clipboard.writeText(parts.join(' '));
      this.copiedBrowserCmd = true;
      window.setTimeout(() => {
        this.copiedBrowserCmd = false;
      }, 1500);
    } catch {
      this.copiedBrowserCmd = false;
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

  private _onGuardrailsChange = (e: CustomEvent<AgentGuardrails>) => {
    this.agentGuardrails = e.detail;
  };

  private _onScopeRefresh = () => {
    const tabsEl = this.shadowRoot?.querySelector('wtk-tabs') as WTKTabs | null;
    const scopeView = tabsEl?.shadowRoot?.querySelector(
      'wapty-scope-view',
    ) as WaptyScopeView | null;
    void scopeView?.refresh();
  };

  private _activateTab(index: number) {
    this.activeTabIndex = index;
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
  }

  private _onTabChange = (e: CustomEvent<{ index: number }>) => {
    if (e.target !== this.shadowRoot?.querySelector('wtk-tabs')) {
      return;
    }
    this._activateTab(e.detail.index);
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

  private _onSendToFuzzer = async (e: CustomEvent<SendToFuzzerDetail>) => {
    const d = e.detail;
    this.activeTabIndex = FUZZER_TAB_INDEX;
    await this.updateComplete;
    const tabsEl = this.shadowRoot?.querySelector('wtk-tabs') as WTKTabs | null;
    const fzView = tabsEl?.shadowRoot?.querySelector(
      'wapty-fuzzer-view',
    ) as WaptyFuzzerView | null;
    fzView?.loadTemplate(d);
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
            .proxyAddr=${this.proxyAddr}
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
        label: 'WebSockets',
        content: () =>
          html`<wapty-ws-view
            .autoConnect=${this.autoConnect}
          ></wapty-ws-view>`,
      },
      {
        label: 'AI / MCP',
        content: () =>
          html`<wapty-ai-view
            .autoLoad=${this.autoConnect}
            .externalGuardrails=${this.agentGuardrails}
          ></wapty-ai-view>`,
      },
    ];

    return html`
      <header>
        <div class="brand-group">
          <div class="brand-logo">
            <svg
              class="brand-icon"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />
              <path d="M8 12l2.5 2.5L16 9" />
            </svg>
            <h1 class="brand">Wapty</h1>
          </div>
          <select
            class="project-select"
            aria-label="Active project"
            @change=${(e: Event) =>
              this._switchProject((e.target as HTMLSelectElement).value)}
          >
            ${this.projects.map(
              p =>
                html`<option value="${p}" ?selected=${p === this.projectName}>
                  Project: ${p}
                </option>`,
            )}
          </select>
          ${this.creatingProject
            ? html`
                <form
                  class="new-project-form"
                  @submit=${this._submitNewProject}
                >
                  <input
                    class="new-project-input"
                    type="text"
                    aria-label="New project name"
                    placeholder="e.g. acme-audit"
                    .value=${this.newProjectInput}
                    @input=${(e: Event) => {
                      this.newProjectInput = (
                        e.target as HTMLInputElement
                      ).value;
                    }}
                    @keydown=${(e: KeyboardEvent) => {
                      if (e.key === 'Escape') {
                        this.creatingProject = false;
                        this.newProjectInput = '';
                      }
                    }}
                  />
                  <button type="submit" class="mini-header-btn">Create</button>
                  <button
                    type="button"
                    class="mini-header-btn"
                    @click=${() => {
                      this.creatingProject = false;
                      this.newProjectInput = '';
                    }}
                  >
                    Cancel
                  </button>
                </form>
              `
            : html`
                <button
                  type="button"
                  class="mini-header-btn"
                  aria-label="New project"
                  title="Create or switch to a named project database"
                  @click=${this._openNewProjectForm}
                >
                  + Project
                </button>
              `}
          ${this.agentGuardrails
            ? html`
                <button
                  type="button"
                  class="ai-pill ${this.agentGuardrails.ActiveRequestsEnabled
                    ? ''
                    : 'readonly'}"
                  aria-label="Toggle AI agent active requests"
                  title="Toggle whether AI agents can send active HTTP requests via MCP"
                  @click=${this._toggleAIReadOnly}
                >
                  ${this.agentGuardrails.ActiveRequestsEnabled
                    ? 'AI: Active'
                    : 'AI: Read-Only'}
                </button>
              `
            : ''}
          ${this.interceptEnabled
            ? html`<span class="intercept-pill">● Intercept ON</span>`
            : ''}
        </div>
        <div class="header-actions">
          <button
            type="button"
            aria-label="Copy browser launch command"
            title="Copy Chrome launch command preconfigured for this proxy (${this
              .proxyAddr}) and CA"
            @click=${this._copyBrowserCmd}
          >
            ${this.copiedBrowserCmd ? 'Copied Cmd!' : 'Browser Cmd'}
          </button>
          <a
            href="${EXPORT_HAR_PATH}"
            download="wapty-history.har"
            title="Export captured HTTP history as HAR 1.2 JSON"
            >Export HAR</a
          >
          <a
            href="${EXPORT_REPORT_PATH}"
            download="wapty-report.md"
            title="Export findings and summary as Markdown report"
            >Export Report (.md)</a
          >
          <a
            href="${CA_CERT_PATH}"
            download="wapty-ca.crt"
            title="Download Wapty root CA certificate to trust HTTPS interception"
            >Download CA (.crt)</a
          >
          ${this.authEnabled
            ? html`
                <button
                  type="button"
                  aria-label="Lock session"
                  title="Clear session cookie and require bearer token"
                  @click=${this._lockSession}
                >
                  Lock
                </button>
              `
            : ''}
          <button
            type="button"
            aria-label="Toggle color theme"
            title="Switch between light and dark theme (Alt+1..9 switches tabs)"
            @click=${this._toggleTheme}
          >
            ${this.theme === 'dark' ? '☀ Light' : '☾ Dark'}
          </button>
        </div>
      </header>
      ${this.appError
        ? html`
            <div class="app-error-bar" role="alert">
              <span>${this.appError}</span>
              <button
                type="button"
                @click=${() => {
                  this.appError = '';
                }}
              >
                Dismiss
              </button>
            </div>
          `
        : ''}
      ${this.authRequired
        ? html`
            <form
              class="auth-bar"
              role="region"
              aria-label="Authentication required"
              @submit=${this._submitAuthToken}
            >
              <strong
                >Authentication required — enter the bearer token configured via
                -auth-token:</strong
              >
              <input
                type="password"
                aria-label="Bearer auth token"
                placeholder="Paste bearer token..."
                .value=${this.authTokenInput}
                @input=${(e: Event) => {
                  this.authTokenInput = (e.target as HTMLInputElement).value;
                }}
              />
              <button type="submit">Unlock</button>
              ${this.authError
                ? html`<span class="auth-error">${this.authError}</span>`
                : ''}
            </form>
          `
        : ''}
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
          @guardrails-change=${this._onGuardrailsChange}
          @send-to-repeater=${this._onSendToRepeater}
          @send-to-fuzzer=${this._onSendToFuzzer}
          @jump-to-history=${this._onJumpToHistory}
        ></wtk-tabs>
      </main>
    `;
  }
}
