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

  private readonly tabState = new Map<number, TabLocalState>();

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      min-height: 0;
      background: #ffffff;
    }
    wtk-tabs {
      flex: 1;
      min-height: 0;
      border: none;
      border-radius: 0;
    }
    .tab-workspace {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      min-height: 0;
    }
    .target-bar {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
      background: #ffffff;
      border-bottom: 1px solid #d9e2ec;
      flex-wrap: wrap;
    }
    .target-bar select,
    .target-bar input[type='text'],
    .target-bar input[type='number'] {
      font-size: 13px;
      padding: 5px 8px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #ffffff;
      color: #102a43;
    }
    .target-bar input.host {
      min-width: 180px;
      flex: 1 1 180px;
    }
    .target-bar input.port {
      width: 76px;
    }
    .send-btn {
      font-size: 13px;
      font-weight: 700;
      padding: 6px 16px;
      border: 1px solid #0d47a1;
      border-radius: 4px;
      background: #1565c0;
      color: #ffffff;
      cursor: pointer;
    }
    .send-btn:disabled {
      opacity: 0.5;
      cursor: default;
    }
    .nav-btn {
      font-size: 12px;
      padding: 4px 8px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #f0f4f8;
      color: #102a43;
      cursor: pointer;
    }
    .nav-btn:disabled {
      opacity: 0.45;
      cursor: default;
    }
    label.check {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      font-size: 12px;
      color: #243b53;
      user-select: none;
    }
    .meta-pills {
      display: inline-flex;
      align-items: center;
      gap: 6px;
      margin-left: auto;
      font-size: 12px;
      color: #243b53;
    }
    .pill {
      padding: 2px 7px;
      border-radius: 10px;
      background: #f0f4f8;
      border: 1px solid #d9e2ec;
      font-weight: 600;
    }
    .error-banner {
      padding: 6px 12px;
      background: #ffebee;
      color: #b71c1c;
      font-size: 12px;
      border-bottom: 1px solid #ffcdd2;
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
    }
    .empty-state {
      padding: 24px;
      color: #486581;
      font-size: 14px;
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: 12px;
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
      this.requestUpdate();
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
      this.requestUpdate();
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
    this.requestUpdate();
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
      this.requestUpdate();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to send request';
    } finally {
      this.sending = false;
    }
  }

  private _renderTabContent(tab: RepeaterTab) {
    const st = this._ensureLocalState(tab);
    const activeEx =
      st.historyIndex >= 0 ? st.exchanges[st.historyIndex] : null;

    return html`
      <div class="tab-workspace">
        <div class="target-bar">
          <select
            aria-label="Target scheme"
            .value=${st.scheme}
            @change=${(e: Event) => {
              st.scheme = (e.target as HTMLSelectElement).value;
              this.requestUpdate();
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
              this.requestUpdate();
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
              this.requestUpdate();
            }}
          />
          <button
            type="button"
            class="send-btn"
            ?disabled=${this.sending}
            @click=${() => this._send(tab)}
          >
            ${this.sending ? 'Sending...' : 'Send'}
          </button>

          <button
            type="button"
            class="nav-btn"
            aria-label="Previous exchange"
            ?disabled=${st.historyIndex <= 0}
            @click=${() => this._stepHistory(tab, -1)}
          >
            ← Prev
          </button>
          <button
            type="button"
            class="nav-btn"
            aria-label="Next exchange"
            ?disabled=${st.historyIndex < 0 ||
            st.historyIndex >= st.exchanges.length - 1}
            @click=${() => this._stepHistory(tab, 1)}
          >
            Next →
          </button>

          <label class="check">
            <input
              type="checkbox"
              .checked=${this.followRedirects}
              @change=${(e: Event) => {
                this.followRedirects = (e.target as HTMLInputElement).checked;
              }}
            />
            Follow redirects
          </label>
          <label class="check">
            <input
              type="checkbox"
              .checked=${!this.keepContentLength}
              @change=${(e: Event) => {
                this.keepContentLength = !(e.target as HTMLInputElement)
                  .checked;
              }}
            />
            Auto Content-Length
          </label>
          <label class="check">
            <input
              type="checkbox"
              .checked=${this.recordInHistory}
              @change=${(e: Event) => {
                this.recordInHistory = (e.target as HTMLInputElement).checked;
              }}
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
                  <span class="pill">Status ${activeEx.StatusCode}</span>
                  <span class="pill">${activeEx.ResponseBytes} B</span>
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
                .original=${tab.RawRequest}
                .value=${st.rawRequest}
                @value-change=${(e: CustomEvent<{ value: string }>) => {
                  st.rawRequest = e.detail.value;
                  this.requestUpdate();
                }}
                @editor-forward=${() => this._send(tab)}
              ></wtk-http-editor>
            </div>
            <div slot="secondary" class="pane">
              <wtk-http-viewer
                title="Response"
                mode="response"
                .original=${activeEx?.RawResponse ?? ''}
                .loading=${this.sending}
              ></wtk-http-viewer>
            </div>
          </wtk-divider>
        </div>
      </div>
    `;
  }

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

    const tabData: TabData[] = this.tabs.map(tab => ({
      label: tab.Name,
      content: () => this._renderTabContent(tab),
    }));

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
      ></wtk-tabs>
    `;
  }
}
