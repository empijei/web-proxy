import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import {
  ScopeRule,
  addScopeRule,
  deleteScopeRule,
  listScope,
  toggleScopeRule,
  updateScopeSettings,
} from './model/scope-api.js';

export interface ScopeChangeDetail {
  rules: ScopeRule[];
  recordInScopeOnly: boolean;
}

@customElement('wapty-scope-view')
export class WaptyScopeView extends LitElement {
  @property({ type: Boolean }) autoLoad = true;

  @state() private rules: ScopeRule[] = [];

  @state() private recordInScopeOnly = false;

  @state() private exclude = false;

  @state() private scheme = '';

  @state() private hostPattern = '';

  @state() private pathPrefix = '';

  @state() private errorMsg = '';

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      background: #ffffff;
      box-sizing: border-box;
      overflow: auto;
      padding: 16px;
      gap: 16px;
    }
    h2 {
      margin: 0;
      font-size: 16px;
      color: #102a43;
    }
    .subtitle {
      margin: 4px 0 0 0;
      font-size: 13px;
      color: #486581;
    }
    .settings-row {
      padding: 10px 12px;
      background: #f0f4f8;
      border: 1px solid #d9e2ec;
      border-radius: 6px;
      display: flex;
      align-items: center;
      gap: 10px;
      font-size: 13px;
      color: #102a43;
    }
    .add-form {
      display: flex;
      align-items: center;
      gap: 8px;
      flex-wrap: wrap;
      padding: 12px;
      background: #f8fafc;
      border: 1px solid #d9e2ec;
      border-radius: 6px;
    }
    .add-form input,
    .add-form select {
      font-size: 13px;
      padding: 6px 8px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #ffffff;
      color: #102a43;
    }
    .add-form input.host {
      min-width: 240px;
      flex: 1 1 240px;
    }
    button {
      font-size: 13px;
      padding: 6px 12px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #f0f4f8;
      color: #102a43;
      cursor: pointer;
      font-weight: 600;
    }
    button.primary {
      background: #102a43;
      border-color: #102a43;
      color: #ffffff;
    }
    button.danger {
      background: #ffffff;
      border-color: #d32f2f;
      color: #b71c1c;
    }
    .error-banner {
      padding: 8px 12px;
      background: #ffebee;
      color: #b71c1c;
      font-size: 13px;
      border-radius: 4px;
      border: 1px solid #ffcdd2;
    }
    table {
      width: 100%;
      border-collapse: collapse;
      font-size: 13px;
    }
    th,
    td {
      border: 1px solid #d9e2ec;
      padding: 8px 10px;
      text-align: left;
    }
    th {
      background: #f0f4f8;
      color: #243b53;
      font-weight: 600;
    }
    .pill {
      display: inline-block;
      font-size: 11px;
      font-weight: 700;
      padding: 2px 6px;
      border-radius: 3px;
      text-transform: uppercase;
    }
    .pill.include {
      background: #e8f5e9;
      color: #1b5e20;
    }
    .pill.exclude {
      background: #ffebee;
      color: #b71c1c;
    }
    .empty {
      color: #627d98;
      font-size: 13px;
      padding: 12px 0;
    }
  `;

  connectedCallback() {
    super.connectedCallback();
    if (this.autoLoad) {
      void this.refresh();
    }
  }

  private _emitChange() {
    this.dispatchEvent(
      new CustomEvent<ScopeChangeDetail>('scope-change', {
        detail: {
          rules: this.rules,
          recordInScopeOnly: this.recordInScopeOnly,
        },
        bubbles: true,
        composed: true,
      }),
    );
  }

  async refresh() {
    this.errorMsg = '';
    try {
      const res = await listScope({});
      this.rules = res.Rules || [];
      this.recordInScopeOnly = Boolean(res.RecordInScopeOnly);
      this._emitChange();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to load scope rules';
    }
  }

  private async _onAdd(e: Event) {
    e.preventDefault();
    this.errorMsg = '';
    try {
      await addScopeRule({
        Exclude: this.exclude,
        Scheme: this.scheme,
        HostPattern: this.hostPattern,
        PathPrefix: this.pathPrefix,
      });
      this.hostPattern = '';
      this.pathPrefix = '';
      await this.refresh();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to add scope rule';
    }
  }

  private async _onToggle(id: number, enabled: boolean) {
    this.errorMsg = '';
    try {
      await toggleScopeRule({ ID: id, Enabled: enabled });
      await this.refresh();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to toggle rule';
    }
  }

  private async _onDelete(id: number) {
    this.errorMsg = '';
    try {
      await deleteScopeRule({ ID: id });
      await this.refresh();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to delete rule';
    }
  }

  private async _onRecordInScopeChange(e: Event) {
    const checked = (e.target as HTMLInputElement).checked;
    this.errorMsg = '';
    try {
      const res = await updateScopeSettings({ RecordInScopeOnly: checked });
      this.recordInScopeOnly = res.RecordInScopeOnly;
      this._emitChange();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to update scope setting';
    }
  }

  render() {
    return html`
      <div>
        <h2>Target Scope</h2>
        <p class="subtitle">
          Include or exclude targets by scheme, host pattern (glob such as
          <code>*.example.com</code> or regex with <code>re:</code> prefix), and
          path prefix.
        </p>
      </div>

      <label class="settings-row">
        <input
          type="checkbox"
          .checked=${this.recordInScopeOnly}
          @change=${this._onRecordInScopeChange}
        />
        <span>
          <strong>Record in-scope traffic only</strong> — skip storing
          out-of-scope requests in SQLite history
        </span>
      </label>

      <form class="add-form" @submit=${this._onAdd}>
        <select
          aria-label="Scope rule action"
          .value=${this.exclude ? 'exclude' : 'include'}
          @change=${(e: Event) => {
            this.exclude = (e.target as HTMLSelectElement).value === 'exclude';
          }}
        >
          <option value="include">Include</option>
          <option value="exclude">Exclude</option>
        </select>
        <select
          aria-label="Scope rule scheme"
          .value=${this.scheme}
          @change=${(e: Event) => {
            this.scheme = (e.target as HTMLSelectElement).value;
          }}
        >
          <option value="">Any scheme</option>
          <option value="https">https</option>
          <option value="http">http</option>
        </select>
        <input
          class="host"
          type="text"
          aria-label="Scope host pattern"
          placeholder="Host pattern (e.g. *.example.com or re:^api\.)"
          .value=${this.hostPattern}
          @input=${(e: Event) => {
            this.hostPattern = (e.target as HTMLInputElement).value;
          }}
        />
        <input
          type="text"
          aria-label="Scope path prefix"
          placeholder="Path prefix (e.g. /api)"
          .value=${this.pathPrefix}
          @input=${(e: Event) => {
            this.pathPrefix = (e.target as HTMLInputElement).value;
          }}
        />
        <button type="submit" class="primary">Add Rule</button>
      </form>

      ${this.errorMsg
        ? html`<div class="error-banner">${this.errorMsg}</div>`
        : ''}
      ${this.rules.length === 0
        ? html`<div class="empty">
            No scope rules defined — all traffic is currently considered in
            scope.
          </div>`
        : html`
            <table>
              <thead>
                <tr>
                  <th>Enabled</th>
                  <th>Action</th>
                  <th>Scheme</th>
                  <th>Host Pattern</th>
                  <th>Path Prefix</th>
                  <th>Actions</th>
                </tr>
              </thead>
              <tbody>
                ${this.rules.map(
                  r => html`
                    <tr>
                      <td>
                        <input
                          type="checkbox"
                          aria-label="Enable scope rule ${r.ID}"
                          .checked=${r.Enabled}
                          @change=${(e: Event) =>
                            this._onToggle(
                              r.ID,
                              (e.target as HTMLInputElement).checked,
                            )}
                        />
                      </td>
                      <td>
                        <span class="pill ${r.Exclude ? 'exclude' : 'include'}"
                          >${r.Exclude ? 'Exclude' : 'Include'}</span
                        >
                      </td>
                      <td>${r.Scheme || 'any'}</td>
                      <td><code>${r.HostPattern || '*'}</code></td>
                      <td><code>${r.PathPrefix || '*'}</code></td>
                      <td>
                        <button
                          type="button"
                          class="danger"
                          @click=${() => this._onDelete(r.ID)}
                        >
                          Delete
                        </button>
                      </td>
                    </tr>
                  `,
                )}
              </tbody>
            </table>
          `}
    `;
  }
}
