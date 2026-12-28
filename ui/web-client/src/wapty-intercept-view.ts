import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import './wtk-divider.js';
import './wtk-http-editor.js';

import { SSEController } from './model/api-client-sse.js';
import {
  INTERCEPT_EVENTS_PATH,
  InterceptPhase,
  InterceptState,
  addBreakpointRule,
  deleteBreakpointRule,
  forwardAllIntercept,
  resolveInterceptItem,
  setInterceptConfig,
  toggleBreakpointRule,
} from './model/intercept-api.js';

export interface InterceptBadgeDetail {
  count: number;
  enabled: boolean;
}

@customElement('wapty-intercept-view')
export class WaptyInterceptView extends LitElement {
  @property({ type: Boolean }) autoConnect = true;

  @state() private interceptState: InterceptState = {
    Version: 0,
    Enabled: false,
    InterceptRequests: true,
    InterceptResponses: false,
    InScopeOnly: false,
    Pending: [],
    Rules: [],
  };

  @state() private selectedPendingId: number | null = null;

  @state() private keepContentLength = false;

  @state() private showRules = false;

  @state() private busy = false;

  @state() private errorMsg = '';

  // Breakpoint rule form state
  @state() private rulePhase: InterceptPhase = 'request';

  @state() private ruleInScopeOnly = false;

  @state() private ruleMethod = '';

  @state() private ruleHost = '';

  @state() private rulePath = '';

  @state() private ruleContentType = '';

  private readonly drafts = new Map<number, string>();

  private sse?: SSEController<InterceptState, Record<string, never>>;

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      min-height: 0;
    }
    .control-bar {
      display: flex;
      align-items: center;
      gap: 10px;
      padding: 8px 12px;
      background: #ffffff;
      border-bottom: 1px solid #d9e2ec;
      flex-wrap: wrap;
    }
    .toggle-btn {
      font-size: 13px;
      font-weight: 700;
      padding: 6px 14px;
      border-radius: 4px;
      border: 1px solid #9fb3c8;
      cursor: pointer;
      background: #f0f4f8;
      color: #102a43;
    }
    .toggle-btn.on {
      background: #c62828;
      border-color: #b71c1c;
      color: #ffffff;
    }
    .action-btn {
      font-size: 13px;
      padding: 6px 12px;
      border-radius: 4px;
      border: 1px solid #bcccdc;
      background: #f0f4f8;
      color: #102a43;
      cursor: pointer;
      font-weight: 600;
    }
    .action-btn.primary {
      background: #1565c0;
      border-color: #0d47a1;
      color: #ffffff;
    }
    .action-btn.danger {
      background: #ffffff;
      border-color: #d32f2f;
      color: #b71c1c;
    }
    .action-btn:disabled {
      opacity: 0.45;
      cursor: default;
    }
    label.check {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      font-size: 13px;
      color: #243b53;
      user-select: none;
    }
    .spacer {
      flex: 1;
    }
    .rules-panel {
      padding: 10px 12px;
      background: #f8fafc;
      border-bottom: 1px solid #d9e2ec;
      font-size: 13px;
    }
    .rules-form {
      display: flex;
      align-items: center;
      gap: 6px;
      flex-wrap: wrap;
      margin-bottom: 8px;
    }
    .rules-form input,
    .rules-form select {
      font-size: 12px;
      padding: 4px 8px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #ffffff;
      color: #102a43;
    }
    .rules-list {
      display: flex;
      flex-direction: column;
      gap: 4px;
    }
    .rule-row {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 4px 8px;
      background: #ffffff;
      border: 1px solid #d9e2ec;
      border-radius: 4px;
    }
    .error-banner {
      padding: 6px 12px;
      background: #ffebee;
      color: #b71c1c;
      font-size: 12px;
      border-bottom: 1px solid #ffcdd2;
    }
    .workspace {
      flex: 1;
      min-height: 0;
      width: 100%;
    }
    .queue-pane {
      height: 100%;
      overflow: auto;
      background: #f8fafc;
      border-right: 1px solid #d9e2ec;
    }
    .queue-header {
      padding: 8px 10px;
      font-size: 12px;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.04em;
      color: #486581;
      border-bottom: 1px solid #d9e2ec;
      background: #f0f4f8;
    }
    .queue-item {
      display: flex;
      flex-direction: column;
      gap: 2px;
      width: 100%;
      text-align: left;
      padding: 8px 10px;
      border: none;
      border-bottom: 1px solid #e4e7eb;
      background: #ffffff;
      cursor: pointer;
      color: #102a43;
      font-family: inherit;
    }
    .queue-item:hover {
      background: #e3f2fd;
    }
    .queue-item.selected {
      background: #bbdefb;
    }
    .queue-top {
      display: flex;
      align-items: center;
      gap: 6px;
      font-size: 12px;
      font-weight: 600;
    }
    .phase-pill {
      font-size: 10px;
      font-weight: 700;
      text-transform: uppercase;
      padding: 1px 5px;
      border-radius: 3px;
      background: #e3f2fd;
      color: #0d47a1;
    }
    .phase-pill.response {
      background: #e8f5e9;
      color: #1b5e20;
    }
    .queue-url {
      font-size: 12px;
      color: #486581;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .empty-queue {
      padding: 16px 12px;
      font-size: 13px;
      color: #627d98;
    }
    .editor-pane {
      height: 100%;
      width: 100%;
      display: flex;
      flex-direction: column;
    }
  `;

  connectedCallback() {
    super.connectedCallback();
    if (!this.sse) {
      this.sse = new SSEController<InterceptState, Record<string, never>>(
        this,
        '',
        INTERCEPT_EVENTS_PATH,
        {},
        {
          autoConnect: this.autoConnect,
          onValue: snap => this._applyState(snap),
        },
      );
      if (this.autoConnect) {
        this.sse.connect();
      }
    }
  }

  private _applyState(snap: InterceptState) {
    if (snap.Version < this.interceptState.Version) {
      return;
    }
    const pending = snap.Pending || [];
    const rules = snap.Rules || [];
    this.interceptState = { ...snap, Pending: pending, Rules: rules };

    // Prune drafts for items no longer pending.
    const liveIds = new Set(pending.map(p => p.ID));
    for (const id of this.drafts.keys()) {
      if (!liveIds.has(id)) {
        this.drafts.delete(id);
      }
    }

    if (
      this.selectedPendingId === null ||
      !liveIds.has(this.selectedPendingId)
    ) {
      this.selectedPendingId = pending.length > 0 ? pending[0].ID : null;
    }

    this.dispatchEvent(
      new CustomEvent<InterceptBadgeDetail>('pending-count-change', {
        detail: { count: pending.length, enabled: snap.Enabled },
        bubbles: true,
        composed: true,
      }),
    );
  }

  private get _selectedItem() {
    return (
      this.interceptState.Pending.find(p => p.ID === this.selectedPendingId) ??
      null
    );
  }

  private get _editorValue(): string {
    const item = this._selectedItem;
    if (!item) return '';
    return this.drafts.get(item.ID) ?? item.Raw;
  }

  private async _updateConfig(
    patch: Partial<{
      Enabled: boolean;
      InterceptRequests: boolean;
      InterceptResponses: boolean;
      InScopeOnly: boolean;
    }>,
  ) {
    this.errorMsg = '';
    try {
      const next = await setInterceptConfig({
        Enabled: patch.Enabled ?? this.interceptState.Enabled,
        InterceptRequests:
          patch.InterceptRequests ?? this.interceptState.InterceptRequests,
        InterceptResponses:
          patch.InterceptResponses ?? this.interceptState.InterceptResponses,
        InScopeOnly: patch.InScopeOnly ?? this.interceptState.InScopeOnly,
      });
      this._applyState(next);
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to update intercept config';
    }
  }

  private async _resolve(action: 'forward' | 'drop') {
    const item = this._selectedItem;
    if (!item || this.busy) return;
    this.busy = true;
    this.errorMsg = '';
    try {
      const editedRaw = this.drafts.get(item.ID);
      await resolveInterceptItem({
        ID: item.ID,
        Action: action,
        EditedRaw:
          action === 'forward' && editedRaw !== undefined && editedRaw !== item.Raw
            ? editedRaw
            : '',
        KeepContentLength: this.keepContentLength,
      });
      this.drafts.delete(item.ID);
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to resolve item';
    } finally {
      this.busy = false;
    }
  }

  private async _forwardAll() {
    if (this.busy) return;
    this.busy = true;
    this.errorMsg = '';
    try {
      await forwardAllIntercept({});
      this.drafts.clear();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to forward all items';
    } finally {
      this.busy = false;
    }
  }

  private async _addRule(e: Event) {
    e.preventDefault();
    this.errorMsg = '';
    try {
      const next = await addBreakpointRule({
        Phase: this.rulePhase,
        InScopeOnly: this.ruleInScopeOnly,
        Method: this.ruleMethod,
        HostPattern: this.ruleHost,
        PathPrefix: this.rulePath,
        ContentType: this.ruleContentType,
      });
      this._applyState(next);
      this.ruleMethod = '';
      this.ruleHost = '';
      this.rulePath = '';
      this.ruleContentType = '';
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to add breakpoint rule';
    }
  }

  private async _toggleRule(id: number, enabled: boolean) {
    this.errorMsg = '';
    try {
      const next = await toggleBreakpointRule({ ID: id, Enabled: enabled });
      this._applyState(next);
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to toggle rule';
    }
  }

  private async _deleteRule(id: number) {
    this.errorMsg = '';
    try {
      const next = await deleteBreakpointRule({ ID: id });
      this._applyState(next);
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to delete rule';
    }
  }

  private _sendToRepeater() {
    const item = this._selectedItem;
    if (!item || item.Phase !== 'request') return;
    this.dispatchEvent(
      new CustomEvent<{
        sourceRoundTripID: number;
        scheme: string;
        host: string;
        rawRequest: string;
        name: string;
      }>('send-to-repeater', {
        detail: {
          sourceRoundTripID: item.RoundTripID,
          scheme: item.Scheme,
          host: item.Host,
          rawRequest: this._editorValue,
          name: `#${item.RoundTripID} ${item.Method} ${item.PathAndQuery.slice(0, 24)}`,
        },
        bubbles: true,
        composed: true,
      }),
    );
  }

  render() {
    const st = this.interceptState;
    const item = this._selectedItem;
    const editorTitle = item
      ? `#${item.RoundTripID} ${item.Phase.toUpperCase()} — ${item.Method} ${item.Host}${item.PathAndQuery}`
      : 'Intercept Editor';

    return html`
      <div class="control-bar">
        <button
          type="button"
          class="toggle-btn ${st.Enabled ? 'on' : ''}"
          aria-pressed="${st.Enabled ? 'true' : 'false'}"
          @click=${() => this._updateConfig({ Enabled: !st.Enabled })}
        >
          Intercept is ${st.Enabled ? 'ON' : 'OFF'}
        </button>

        <button
          type="button"
          class="action-btn primary"
          ?disabled=${!item || this.busy}
          @click=${() => this._resolve('forward')}
        >
          Forward
        </button>
        <button
          type="button"
          class="action-btn danger"
          ?disabled=${!item || this.busy}
          @click=${() => this._resolve('drop')}
        >
          Drop
        </button>
        <button
          type="button"
          class="action-btn"
          ?disabled=${st.Pending.length === 0 || this.busy}
          @click=${this._forwardAll}
        >
          Forward All (${st.Pending.length})
        </button>
        <button
          type="button"
          class="action-btn"
          ?disabled=${!item || item.Phase !== 'request'}
          @click=${this._sendToRepeater}
        >
          Send to Repeater
        </button>

        <label class="check">
          <input
            type="checkbox"
            .checked=${st.InterceptRequests}
            @change=${(e: Event) =>
              this._updateConfig({
                InterceptRequests: (e.target as HTMLInputElement).checked,
              })}
          />
          Requests
        </label>
        <label class="check">
          <input
            type="checkbox"
            .checked=${st.InterceptResponses}
            @change=${(e: Event) =>
              this._updateConfig({
                InterceptResponses: (e.target as HTMLInputElement).checked,
              })}
          />
          Responses
        </label>
        <label class="check">
          <input
            type="checkbox"
            .checked=${st.InScopeOnly}
            @change=${(e: Event) =>
              this._updateConfig({
                InScopeOnly: (e.target as HTMLInputElement).checked,
              })}
          />
          In-scope only
        </label>
        <label class="check">
          <input
            type="checkbox"
            .checked=${!this.keepContentLength}
            @change=${(e: Event) => {
              this.keepContentLength = !(e.target as HTMLInputElement).checked;
            }}
          />
          Auto Content-Length
        </label>

        <span class="spacer"></span>

        <button
          type="button"
          class="action-btn"
          @click=${() => {
            this.showRules = !this.showRules;
          }}
        >
          Breakpoint Rules (${st.Rules.length})
        </button>
      </div>

      ${this.showRules
        ? html`
            <div class="rules-panel">
              <form class="rules-form" @submit=${this._addRule}>
                <select
                  aria-label="Breakpoint phase"
                  .value=${this.rulePhase}
                  @change=${(e: Event) => {
                    this.rulePhase = (e.target as HTMLSelectElement)
                      .value as InterceptPhase;
                  }}
                >
                  <option value="request">Request</option>
                  <option value="response">Response</option>
                  <option value="both">Both</option>
                </select>
                <input
                  type="text"
                  aria-label="Breakpoint method"
                  placeholder="Method (e.g. POST)"
                  .value=${this.ruleMethod}
                  @input=${(e: Event) => {
                    this.ruleMethod = (e.target as HTMLInputElement).value;
                  }}
                />
                <input
                  type="text"
                  aria-label="Breakpoint host pattern"
                  placeholder="Host (glob or re:...)"
                  .value=${this.ruleHost}
                  @input=${(e: Event) => {
                    this.ruleHost = (e.target as HTMLInputElement).value;
                  }}
                />
                <input
                  type="text"
                  aria-label="Breakpoint path prefix"
                  placeholder="Path prefix"
                  .value=${this.rulePath}
                  @input=${(e: Event) => {
                    this.rulePath = (e.target as HTMLInputElement).value;
                  }}
                />
                <input
                  type="text"
                  aria-label="Breakpoint content type"
                  placeholder="Content-Type"
                  .value=${this.ruleContentType}
                  @input=${(e: Event) => {
                    this.ruleContentType = (e.target as HTMLInputElement).value;
                  }}
                />
                <label class="check">
                  <input
                    type="checkbox"
                    .checked=${this.ruleInScopeOnly}
                    @change=${(e: Event) => {
                      this.ruleInScopeOnly = (
                        e.target as HTMLInputElement
                      ).checked;
                    }}
                  />
                  In-scope
                </label>
                <button type="submit" class="action-btn primary">
                  Add Rule
                </button>
              </form>
              <div class="rules-list">
                ${st.Rules.length === 0
                  ? html`<span style="color:#627d98;"
                      >No conditional rules configured — global Requests /
                      Responses / In-scope flags apply.</span
                    >`
                  : st.Rules.map(
                      r => html`
                        <div class="rule-row">
                          <input
                            type="checkbox"
                            aria-label="Enable breakpoint rule ${r.ID}"
                            .checked=${r.Enabled}
                            @change=${(e: Event) =>
                              this._toggleRule(
                                r.ID,
                                (e.target as HTMLInputElement).checked,
                              )}
                          />
                          <strong>${r.Phase}</strong>
                          <span>method=${r.Method || '*'}</span>
                          <span>host=${r.HostPattern || '*'}</span>
                          <span>path=${r.PathPrefix || '*'}</span>
                          ${r.ContentType
                            ? html`<span>ct=${r.ContentType}</span>`
                            : ''}
                          ${r.InScopeOnly ? html`<span>[in-scope]</span>` : ''}
                          <span class="spacer"></span>
                          <button
                            type="button"
                            class="action-btn danger"
                            @click=${() => this._deleteRule(r.ID)}
                          >
                            Delete
                          </button>
                        </div>
                      `,
                    )}
              </div>
            </div>
          `
        : ''}
      ${this.errorMsg
        ? html`<div class="error-banner">${this.errorMsg}</div>`
        : ''}

      <div class="workspace">
        <wtk-divider direction="vertical">
          <div slot="primary" class="queue-pane">
            <div class="queue-header">
              Pending Queue (${st.Pending.length})
            </div>
            ${st.Pending.length === 0
              ? html`<div class="empty-queue">
                  ${st.Enabled
                    ? 'Waiting for matching proxy traffic...'
                    : 'Interception is off. Turn it ON to pause requests or responses in flight.'}
                </div>`
              : st.Pending.map(
                  p => html`
                    <button
                      type="button"
                      class="queue-item ${p.ID === this.selectedPendingId
                        ? 'selected'
                        : ''}"
                      @click=${() => {
                        this.selectedPendingId = p.ID;
                      }}
                    >
                      <div class="queue-top">
                        <span>#${p.RoundTripID}</span>
                        <span class="phase-pill ${p.Phase}">${p.Phase}</span>
                        <span>${p.Method}</span>
                        ${p.StatusCode
                          ? html`<span>(${p.StatusCode})</span>`
                          : ''}
                      </div>
                      <div class="queue-url">
                        ${p.Host}${p.PathAndQuery}
                      </div>
                    </button>
                  `,
                )}
          </div>
          <div slot="secondary" class="editor-pane">
            <wtk-http-editor
              .title=${editorTitle}
              .original=${item?.Raw ?? ''}
              .value=${this._editorValue}
              .disabled=${!item || this.busy}
              @value-change=${(e: CustomEvent<{ value: string }>) => {
                if (item) {
                  this.drafts.set(item.ID, e.detail.value);
                  this.requestUpdate();
                }
              }}
              @editor-forward=${() => this._resolve('forward')}
              @editor-drop=${() => this._resolve('drop')}
            ></wtk-http-editor>
          </div>
        </wtk-divider>
      </div>
    `;
  }
}
