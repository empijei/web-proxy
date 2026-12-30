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
  skipStaticAssets: boolean;
}

@customElement('wapty-scope-view')
export class WaptyScopeView extends LitElement {
  @property({ type: Boolean }) autoLoad = true;

  @state() private rules: ScopeRule[] = [];

  @state() private recordInScopeOnly = false;

  @state() private skipStaticAssets = true;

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
      background: var(--wapty-bg, #f1f5f9);
      color: var(--wapty-text, #0f172a);
      box-sizing: border-box;
      overflow: auto;
      padding: 16px 20px;
      gap: 14px;
    }
    h2 {
      margin: 0;
      font-size: 16px;
      color: var(--wapty-text, #0f172a);
    }
    .subtitle {
      margin: 4px 0 0 0;
      font-size: 13px;
      color: var(--wapty-text-muted, #475569);
    }
    .settings-row {
      padding: 11px 14px;
      background: var(--wapty-surface, #ffffff);
      border: 1px solid var(--wapty-border, #e2e8f0);
      border-radius: 8px;
      display: flex;
      align-items: center;
      gap: 10px;
      font-size: 13px;
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
    }
    .add-form {
      display: flex;
      align-items: center;
      gap: 8px;
      flex-wrap: wrap;
      padding: 12px 14px;
      background: var(--wapty-surface, #ffffff);
      border: 1px solid var(--wapty-border, #e2e8f0);
      border-radius: 8px;
    }
    .add-form input,
    .add-form select {
      font-family: inherit;
      font-size: 13px;
      padding: 6px 9px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .add-form input.host {
      min-width: 240px;
      flex: 1 1 240px;
    }
    button {
      font-family: inherit;
      font-size: 12.5px;
      padding: 6px 12px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface-alt, #f8fafc);
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
      font-weight: 600;
    }
    button.primary {
      background: var(--wapty-accent, #1d4ed8);
      border-color: var(--wapty-accent, #1d4ed8);
      color: #ffffff;
    }
    button.primary:hover {
      background: var(--wapty-accent-hover, #1e40af);
    }
    button.danger {
      background: var(--wapty-surface, #ffffff);
      border-color: var(--wapty-danger-border, #fca5a5);
      color: var(--wapty-danger, #b91c1c);
    }
    button.danger:hover {
      background: var(--wapty-danger-bg, #fef2f2);
    }
    .error-banner {
      padding: 8px 12px;
      background: var(--wapty-danger-bg, #fef2f2);
      color: var(--wapty-danger, #b91c1c);
      font-size: 13px;
      border-radius: 5px;
      border: 1px solid var(--wapty-danger-border, #fca5a5);
    }
    table {
      width: 100%;
      border-collapse: collapse;
      font-size: 13px;
      background: var(--wapty-surface, #ffffff);
      border: 1px solid var(--wapty-border, #e2e8f0);
      border-radius: 8px;
      overflow: hidden;
    }
    th,
    td {
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      padding: 9px 12px;
      text-align: left;
    }
    th {
      background: var(--wapty-surface-alt, #f8fafc);
      color: var(--wapty-text-muted, #475569);
      font-size: 11.5px;
      text-transform: uppercase;
      letter-spacing: 0.03em;
      font-weight: 600;
    }
    tbody tr:last-child td {
      border-bottom: none;
    }
    tbody tr:hover {
      background: var(--wapty-row-hover, #eff6ff);
    }
    .pill {
      display: inline-block;
      font-size: 11px;
      font-weight: 700;
      padding: 2px 7px;
      border-radius: 4px;
      text-transform: uppercase;
    }
    .pill.include {
      background: var(--wapty-pill-green-bg, #dcfce7);
      color: var(--wapty-pill-green-text, #166534);
    }
    .pill.exclude {
      background: var(--wapty-pill-red-bg, #fee2e2);
      color: var(--wapty-pill-red-text, #991b1b);
    }
    .empty {
      color: var(--wapty-text-muted, #475569);
      background: var(--wapty-surface, #ffffff);
      border: 1px dashed var(--wapty-border-strong, #cbd5e1);
      border-radius: 8px;
      font-size: 13px;
      padding: 24px;
      text-align: center;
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
          skipStaticAssets: this.skipStaticAssets,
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
      this.skipStaticAssets =
        res.SkipStaticAssets === undefined ? true : Boolean(res.SkipStaticAssets);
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
      this.skipStaticAssets = res.SkipStaticAssets;
      this._emitChange();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to update scope setting';
    }
  }

  private async _onSkipStaticChange(e: Event) {
    const checked = (e.target as HTMLInputElement).checked;
    this.errorMsg = '';
    try {
      const res = await updateScopeSettings({ SkipStaticAssets: checked });
      this.recordInScopeOnly = res.RecordInScopeOnly;
      this.skipStaticAssets = res.SkipStaticAssets;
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

      <label class="settings-row">
        <input
          type="checkbox"
          .checked=${this.skipStaticAssets}
          @change=${this._onSkipStaticChange}
        />
        <span>
          <strong>Skip storing static media &amp; CSS</strong> — skip storing
          images, CSS, audio, video, and fonts in SQLite history (on by default;
          JavaScript, API traffic, errors, and edited messages are still stored)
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
            No scope rules defined — proxy history records all traffic, while AI
            agent active requests (<code>replay_request</code>,
            <code>fuzz_request</code>) stay blocked until you add an Include
            rule.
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
