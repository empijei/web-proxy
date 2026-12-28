import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import './wtk-tabs.js';
import './wtk-divider.js';
import './wtk-http-editor.js';
import './wtk-http-viewer.js';

import type { TabData } from './wtk-tabs.js';
import {
  RepeaterCreateTabRequest,
  RepeaterExchange,
  RepeaterTab,
  createRepeaterTab,
  deleteRepeaterTab,
  listRepeaterHistory,
  listRepeaterTabs,
  sendRepeaterRequest,
  updateRepeaterTab,
} from './model/repeater-api.js';

interface TabLocalState {
  scheme: string;
  host: string;
  port: string;
  rawRequest: string;
  exchanges: RepeaterExchange[];
  historyIndex: number; // -1 when empty
  loadedHistory: boolean;
}

function statusClass(code: number): string {
  if (code >= 500) return 's-5xx';
  if (code >= 400) return 's-4xx';
  if (code >= 300) return 's-3xx';
  return 's-2xx';
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(2)} MB`;
}

/**
 * Dedicated shadow-DOM element for each Repeater tab's workspace so styles
 * apply cleanly when rendered inside <wtk-tabs>.
 */
@customElement('wapty-repeater-pane')
export class WaptyRepeaterPane extends LitElement {
  @property({ attribute: false }) tab!: RepeaterTab;

  @property({ attribute: false }) tabState!: TabLocalState;

  @property({ type: Boolean }) followRedirects = false;

  @property({ type: Boolean }) keepContentLength = false;

  @property({ type: Boolean }) recordInHistory = true;

  @property({ type: Boolean }) sending = false;

  @property({ type: String }) errorMsg = '';

  @property({ type: Number }) revision = 0;

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      min-height: 0;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .target-bar {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
      background: var(--wapty-surface, #ffffff);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      flex-wrap: wrap;
      flex: 0 0 auto;
    }
    .target-bar select,
    .target-bar input[type='text'],
    .target-bar input[type='number'] {
      font-family: inherit;
      font-size: 13px;
      padding: 5px 8px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .target-bar input.host {
      min-width: 180px;
      flex: 1 1 180px;
      max-width: 340px;
    }
    .target-bar input.port {
      width: 78px;
    }
    .send-btn {
      font-family: inherit;
      font-size: 13px;
      font-weight: 600;
      padding: 5px 16px;
      border: 1px solid var(--wapty-accent, #1d4ed8);
      border-radius: 5px;
      background: var(--wapty-accent, #1d4ed8);
      color: #ffffff;
      cursor: pointer;
      transition: background 0.15s;
    }
    .send-btn:hover:not(:disabled) {
      background: var(--wapty-accent-hover, #1e40af);
    }
    .send-btn:disabled {
      opacity: 0.5;
      cursor: default;
    }
    .nav-btn {
      font-family: inherit;
      font-size: 12px;
      font-weight: 500;
      padding: 5px 9px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface-alt, #f8fafc);
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
    }
    .nav-btn:hover:not(:disabled) {
      background: var(--wapty-surface-hover, #f1f5f9);
    }
    .nav-btn:disabled {
      opacity: 0.45;
      cursor: default;
    }
    label.check {
      display: inline-flex;
      align-items: center;
      gap: 5px;
      font-size: 12px;
      color: var(--wapty-text-secondary, #334155);
      user-select: none;
      cursor: pointer;
    }
    .meta-pills {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      margin-left: auto;
      font-size: 12px;
      font-variant-numeric: tabular-nums;
    }
    .pill {
      padding: 2px 8px;
      border-radius: 999px;
      background: var(--wapty-surface-alt, #f8fafc);
      border: 1px solid var(--wapty-border, #e2e8f0);
      color: var(--wapty-text-secondary, #334155);
      font-weight: 600;
    }
    .pill.s-2xx {
      background: var(--wapty-pill-green-bg, #dcfce7);
      border-color: transparent;
      color: var(--wapty-pill-green-text, #166534);
    }
    .pill.s-3xx {
      background: var(--wapty-pill-blue-bg, #dbeafe);
      border-color: transparent;
      color: var(--wapty-pill-blue-text, #1e40af);
    }
    .pill.s-4xx {
      background: var(--wapty-pill-amber-bg, #fef3c7);
      border-color: transparent;
      color: var(--wapty-pill-amber-text, #92400e);
    }
    .pill.s-5xx {
      background: var(--wapty-pill-red-bg, #fee2e2);
      border-color: transparent;
      color: var(--wapty-pill-red-text, #991b1b);
    }
    .error-banner {
      padding: 6px 12px;
      background: var(--wapty-danger-bg, #fef2f2);
      color: var(--wapty-danger, #b91c1c);
      font-size: 12px;
      border-bottom: 1px solid var(--wapty-danger-border, #fca5a5);
      flex: 0 0 auto;
    }
    .split-area {
      flex: 1;
      min-height: 0;
      width: 100%;
    }
    .pane {
      height: 100%;
      width: 100%;
      display: flex;
      flex-direction: column;
      min-height: 0;
    }
  `;

  private _emit(name: string, detail?: unknown) {
    this.dispatchEvent(
      new CustomEvent(name, { detail, bubbles: true, composed: true }),
    );
  }

  render() {
    const st = this.tabState;
    if (!st || !this.tab) return html``;
    const activeEx =
      st.historyIndex >= 0 ? st.exchanges[st.historyIndex] : null;

    return html`
      <div class="target-bar">
        <select
          aria-label="Target scheme"
          .value=${st.scheme}
          @change=${(e: Event) => {
            st.scheme = (e.target as HTMLSelectElement).value;
            this._emit('pane-change');
          }}
        >
          <option value="https">https</option>
          <option value="http">http</option>
        </select>
        <input
          class="host"
          type="text"
          aria-label="Target host"
          placeholder="Target host (e.g. example.com)"
          .value=${st.host}
          @input=${(e: Event) => {
            st.host = (e.target as HTMLInputElement).value;
            this._emit('pane-change');
          }}
        />
        <input
          class="port"
          type="number"
          aria-label="Target port"
          placeholder="Port"
          .value=${st.port}
          @input=${(e: Event) => {
            st.port = (e.target as HTMLInputElement).value;
            this._emit('pane-change');
          }}
        />
        <button
          type="button"
          class="send-btn"
          ?disabled=${this.sending}
          @click=${() => this._emit('pane-send', { tab: this.tab })}
        >
          ${this.sending ? 'Sending...' : 'Send'}
        </button>

        <button
          type="button"
          class="nav-btn"
          aria-label="Previous exchange"
          ?disabled=${st.historyIndex <= 0}
          @click=${() => this._emit('pane-step', { tab: this.tab, delta: -1 })}
        >
          ← Prev
        </button>
        <button
          type="button"
          class="nav-btn"
          aria-label="Next exchange"
          ?disabled=${st.historyIndex < 0 ||
          st.historyIndex >= st.exchanges.length - 1}
          @click=${() => this._emit('pane-step', { tab: this.tab, delta: 1 })}
        >
          Next →
        </button>
        <button
          type="button"
          class="nav-btn"
          ?disabled=${!st.rawRequest}
          @click=${() => {
            const portNum = st.port.trim() ? parseInt(st.port.trim(), 10) : 0;
            this._emit('send-to-fuzzer', {
              scheme: st.scheme,
              host: st.host.trim(),
              port: Number.isNaN(portNum) ? 0 : portNum,
              rawRequest: st.rawRequest,
            });
          }}
        >
          Send to Fuzzer
        </button>

        <label class="check">
          <input
            type="checkbox"
            .checked=${this.followRedirects}
            @change=${(e: Event) =>
              this._emit('pane-opt', {
                key: 'followRedirects',
                value: (e.target as HTMLInputElement).checked,
              })}
          />
          Follow redirects
        </label>
        <label class="check">
          <input
            type="checkbox"
            .checked=${!this.keepContentLength}
            @change=${(e: Event) =>
              this._emit('pane-opt', {
                key: 'keepContentLength',
                value: !(e.target as HTMLInputElement).checked,
              })}
          />
          Auto Content-Length
        </label>
        <label class="check">
          <input
            type="checkbox"
            .checked=${this.recordInHistory}
            @change=${(e: Event) =>
              this._emit('pane-opt', {
                key: 'recordInHistory',
                value: (e.target as HTMLInputElement).checked,
              })}
          />
          Log to History
        </label>

        <div class="meta-pills">
          ${st.exchanges.length > 0
            ? html`<span class="pill"
                >${st.historyIndex + 1} / ${st.exchanges.length}</span
              >`
            : ''}
          ${activeEx
            ? html`
                <span class="pill ${statusClass(activeEx.StatusCode)}"
                  >Status ${activeEx.StatusCode}</span
                >
                <span class="pill">${formatBytes(activeEx.ResponseBytes)}</span>
                <span class="pill">${activeEx.DurationMS} ms</span>
              `
            : ''}
        </div>
      </div>

      ${this.errorMsg
        ? html`<div class="error-banner">${this.errorMsg}</div>`
        : ''}

      <div class="split-area">
        <wtk-divider direction="vertical">
          <div slot="primary" class="pane">
            <wtk-http-editor
              title="Request"
              shortcutHint="Ctrl+Enter: Send"
              placeholder="Write or paste a raw HTTP request..."
              .original=${this.tab.RawRequest}
              .value=${st.rawRequest}
              @value-change=${(e: CustomEvent<{ value: string }>) => {
                st.rawRequest = e.detail.value;
                this._emit('pane-change');
              }}
              @editor-forward=${() =>
                this._emit('pane-send', { tab: this.tab })}
            ></wtk-http-editor>
          </div>
          <div slot="secondary" class="pane">
            <wtk-http-viewer
              title="Response"
              mode="response"
              emptyText="Click Send (or press Ctrl+Enter) to view the HTTP response."
              .original=${activeEx?.RawResponse ?? ''}
              .loading=${this.sending}
            ></wtk-http-viewer>
          </div>
        </wtk-divider>
      </div>
    `;
  }
}

@customElement('wapty-repeater-view')
export class WaptyRepeaterView extends LitElement {
  @property({ type: Boolean }) autoLoad = true;

  @state() private tabs: RepeaterTab[] = [];

  @state() private activeIndex = 0;

  @state() private followRedirects = false;

  @state() private keepContentLength = false;

  @state() private recordInHistory = true;

  @state() private sending = false;

  @state() private errorMsg = '';

  @state() private revision = 0;

  private readonly tabState = new Map<number, TabLocalState>();

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      min-height: 0;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    wtk-tabs {
      flex: 1;
      min-height: 0;
      border: none;
      border-radius: 0;
    }
    .send-btn {
      font-family: inherit;
      font-size: 13px;
      font-weight: 600;
      padding: 7px 16px;
      border: 1px solid var(--wapty-accent, #1d4ed8);
      border-radius: 5px;
      background: var(--wapty-accent, #1d4ed8);
      color: #ffffff;
      cursor: pointer;
    }
    .send-btn:hover {
      background: var(--wapty-accent-hover, #1e40af);
    }
    .error-banner {
      padding: 6px 12px;
      background: var(--wapty-danger-bg, #fef2f2);
      color: var(--wapty-danger, #b91c1c);
      font-size: 12px;
      border-bottom: 1px solid var(--wapty-danger-border, #fca5a5);
    }
    .empty-state {
      padding: 48px 24px;
      color: var(--wapty-text-muted, #475569);
      font-size: 14px;
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      text-align: center;
      gap: 14px;
      flex: 1;
    }
  `;

  connectedCallback() {
    super.connectedCallback();
    if (this.autoLoad) {
      void this.loadTabs();
    }
  }

  private _ensureLocalState(tab: RepeaterTab): TabLocalState {
    let st = this.tabState.get(tab.ID);
    if (!st) {
      st = {
        scheme: tab.Scheme || 'https',
        host: tab.Host || '',
        port: tab.Port > 0 ? String(tab.Port) : '',
        rawRequest: tab.RawRequest || '',
        exchanges: [],
        historyIndex: -1,
        loadedHistory: false,
      };
      this.tabState.set(tab.ID, st);
    }
    return st;
  }

  async loadTabs() {
    this.errorMsg = '';
    try {
      const res = await listRepeaterTabs({});
      this.tabs = res.Tabs || [];
      for (const tab of this.tabs) {
        this._ensureLocalState(tab);
      }
      if (this.tabs.length > 0) {
        this.activeIndex = Math.min(this.activeIndex, this.tabs.length - 1);
        await this._loadHistoryForTab(this.tabs[this.activeIndex].ID);
      }
      this.revision += 1;
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to load Repeater tabs';
    }
  }

  private async _loadHistoryForTab(tabID: number) {
    const st = this.tabState.get(tabID);
    if (!st || st.loadedHistory) return;
    try {
      const res = await listRepeaterHistory({ TabID: tabID });
      st.exchanges = res.Exchanges || [];
      st.historyIndex = st.exchanges.length - 1;
      st.loadedHistory = true;
      this.revision += 1;
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to load tab history';
    }
  }

  async openNewTab(req: RepeaterCreateTabRequest = {}) {
    this.errorMsg = '';
    try {
      const res = await createRepeaterTab(req);
      const tab = res.Tab;
      this.tabs = [...this.tabs, tab];
      const st = this._ensureLocalState(tab);
      st.loadedHistory = true;
      this.activeIndex = this.tabs.length - 1;
      this.revision += 1;
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to create Repeater tab';
    }
  }

  private async _onTabChange(e: CustomEvent<{ index: number }>) {
    this.activeIndex = e.detail.index;
    const tab = this.tabs[this.activeIndex];
    if (tab) {
      await this._loadHistoryForTab(tab.ID);
    }
  }

  private async _onTabRename(e: CustomEvent<{ index: number; label: string }>) {
    const tab = this.tabs[e.detail.index];
    if (!tab) return;
    this.errorMsg = '';
    try {
      const res = await updateRepeaterTab({ ID: tab.ID, Name: e.detail.label });
      this.tabs = this.tabs.map(t => (t.ID === tab.ID ? res.Tab : t));
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to rename tab';
    }
  }

  private async _onTabClose(e: CustomEvent<{ index: number }>) {
    const tab = this.tabs[e.detail.index];
    if (!tab) return;
    this.errorMsg = '';
    try {
      await deleteRepeaterTab({ ID: tab.ID });
      this.tabState.delete(tab.ID);
      this.tabs = this.tabs.filter(t => t.ID !== tab.ID);
      if (this.activeIndex >= this.tabs.length) {
        this.activeIndex = Math.max(0, this.tabs.length - 1);
      }
      if (this.tabs[this.activeIndex]) {
        await this._loadHistoryForTab(this.tabs[this.activeIndex].ID);
      }
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to close tab';
    }
  }

  private _stepHistory(tab: RepeaterTab, delta: number) {
    const st = this._ensureLocalState(tab);
    if (st.exchanges.length === 0) return;
    const next = Math.min(
      st.exchanges.length - 1,
      Math.max(0, st.historyIndex + delta),
    );
    st.historyIndex = next;
    const ex = st.exchanges[next];
    if (ex) {
      st.scheme = ex.Scheme;
      st.host = ex.Host;
      st.port = ex.Port > 0 ? String(ex.Port) : '';
      st.rawRequest = ex.RawRequest;
    }
    this.revision += 1;
  }

  private async _send(tab: RepeaterTab) {
    if (this.sending) return;
    const st = this._ensureLocalState(tab);
    const portNum = st.port.trim() ? parseInt(st.port.trim(), 10) : 0;

    this.sending = true;
    this.errorMsg = '';
    try {
      const res = await sendRepeaterRequest({
        TabID: tab.ID,
        Scheme: st.scheme,
        Host: st.host.trim(),
        Port: Number.isNaN(portNum) ? 0 : portNum,
        RawRequest: st.rawRequest,
        FollowRedirects: this.followRedirects,
        KeepContentLength: this.keepContentLength,
        RecordInHistory: this.recordInHistory,
      });
      st.exchanges = [...st.exchanges, res.Exchange];
      st.historyIndex = st.exchanges.length - 1;
      this.tabs = this.tabs.map(t => (t.ID === tab.ID ? res.Tab : t));
      this.revision += 1;
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to send request';
    } finally {
      this.sending = false;
    }
  }

  private _onPaneOpt = (
    e: CustomEvent<{ key: string; value: boolean }>,
  ) => {
    if (e.detail.key === 'followRedirects') {
      this.followRedirects = e.detail.value;
    } else if (e.detail.key === 'keepContentLength') {
      this.keepContentLength = e.detail.value;
    } else if (e.detail.key === 'recordInHistory') {
      this.recordInHistory = e.detail.value;
    }
  };

  render() {
    if (this.tabs.length === 0) {
      return html`
        ${this.errorMsg
          ? html`<div class="error-banner">${this.errorMsg}</div>`
          : ''}
        <div class="empty-state">
          <div>
            No Repeater tabs open. Create a new tab or click
            <strong>Send to Repeater</strong> from HTTP History or Intercept.
          </div>
          <button
            type="button"
            class="send-btn"
            @click=${() => this.openNewTab()}
          >
            + New Repeater Tab
          </button>
        </div>
      `;
    }

    const tabData: TabData[] = this.tabs.map(tab => {
      const st = this._ensureLocalState(tab);
      return {
        label: tab.Name,
        content: () => html`
          <wapty-repeater-pane
            .tab=${tab}
            .tabState=${st}
            .followRedirects=${this.followRedirects}
            .keepContentLength=${this.keepContentLength}
            .recordInHistory=${this.recordInHistory}
            .sending=${this.sending}
            .errorMsg=${this.errorMsg}
            .revision=${this.revision}
          ></wapty-repeater-pane>
        `,
      };
    });

    return html`
      <wtk-tabs
        .tabs=${tabData}
        .activeIndex=${this.activeIndex}
        .addable=${true}
        .closable=${true}
        .renameable=${true}
        @tab-change=${this._onTabChange}
        @tab-add=${() => this.openNewTab()}
        @tab-rename=${this._onTabRename}
        @tab-close=${this._onTabClose}
        @pane-change=${() => {
          this.revision += 1;
        }}
        @pane-send=${(e: CustomEvent<{ tab: RepeaterTab }>) =>
          this._send(e.detail.tab)}
        @pane-step=${(e: CustomEvent<{ tab: RepeaterTab; delta: number }>) =>
          this._stepHistory(e.detail.tab, e.detail.delta)}
        @pane-opt=${this._onPaneOpt}
      ></wtk-tabs>
    `;
  }
}
