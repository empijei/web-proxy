import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import {
  RewriteRule,
  addRewriteRule,
  deleteRewriteRule,
  listRewriteRules,
  toggleRewriteRule,
} from './model/mvp5-api.js';

@customElement('wapty-rewrite-view')
export class WaptyRewriteView extends LitElement {
  @property({ type: Boolean }) autoLoad = true;

  @state() private rules: RewriteRule[] = [];

  @state() private phase: 'request' | 'response' = 'request';

  @state() private target: 'header' | 'body' = 'header';

  @state() private isRegex = false;

  @state() private matchPattern = '';

  @state() private replacement = '';

  @state() private comment = '';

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
    .presets {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
    }
    .form {
      display: flex;
      align-items: center;
      gap: 8px;
      flex-wrap: wrap;
      padding: 12px 14px;
      background: var(--wapty-surface, #ffffff);
      border: 1px solid var(--wapty-border, #e2e8f0);
      border-radius: 8px;
    }
    .form input[type='text'],
    .form select {
      font-family: inherit;
      font-size: 13px;
      padding: 6px 9px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .form input.wide {
      min-width: 180px;
      flex: 1 1 180px;
    }
    label.check {
      display: inline-flex;
      align-items: center;
      gap: 5px;
      font-size: 13px;
      color: var(--wapty-text-secondary, #334155);
      cursor: pointer;
    }
    button {
      font-family: inherit;
      font-size: 12.5px;
      padding: 6px 12px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
      font-weight: 600;
    }
    button:hover {
      background: var(--wapty-surface-hover, #f1f5f9);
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
    .error {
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
    .pill.request {
      background: var(--wapty-pill-blue-bg, #dbeafe);
      color: var(--wapty-pill-blue-text, #1e40af);
    }
    .pill.response {
      background: var(--wapty-pill-green-bg, #dcfce7);
      color: var(--wapty-pill-green-text, #166534);
    }
    .pill.target {
      background: var(--wapty-surface-alt, #f8fafc);
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      color: var(--wapty-text-secondary, #334155);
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

  async refresh() {
    this.errorMsg = '';
    try {
      const res = await listRewriteRules({});
      this.rules = res.Rules || [];
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to load rewrite rules';
    }
  }

  private async _add(e: Event) {
    e.preventDefault();
    this.errorMsg = '';
    try {
      await addRewriteRule({
        Phase: this.phase,
        Target: this.target,
        IsRegex: this.isRegex,
        MatchPattern: this.matchPattern,
        Replacement: this.replacement,
        Comment: this.comment,
      });
      this.matchPattern = '';
      this.replacement = '';
      this.comment = '';
      await this.refresh();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to add rewrite rule';
    }
  }

  private async _toggle(id: number, enabled: boolean) {
    this.errorMsg = '';
    try {
      await toggleRewriteRule({ ID: id, Enabled: enabled });
      await this.refresh();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to toggle rule';
    }
  }

  private async _delete(id: number) {
    this.errorMsg = '';
    try {
      await deleteRewriteRule({ ID: id });
      await this.refresh();
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to delete rule';
    }
  }

  private _applyPreset(
    phase: 'request' | 'response',
    target: 'header' | 'body',
    match: string,
    replace: string,
    comment: string,
  ) {
    this.phase = phase;
    this.target = target;
    this.isRegex = false;
    this.matchPattern = match;
    this.replacement = replace;
    this.comment = comment;
  }

  render() {
    return html`
      <div>
        <h2>Match &amp; Replace</h2>
        <p class="subtitle">
          Ordered automatic rewrite rules applied to proxied requests and
          responses. Leave Match empty on a Header rule to add/set a header;
          leave Replace empty to strip matching headers.
        </p>
      </div>

      <div class="presets">
        <button
          type="button"
          @click=${() =>
            this._applyPreset(
              'response',
              'header',
              'Content-Security-Policy:',
              '',
              'Strip CSP header',
            )}
        >
          Preset: Strip CSP
        </button>
        <button
          type="button"
          @click=${() =>
            this._applyPreset(
              'response',
              'header',
              'Strict-Transport-Security:',
              '',
              'Strip HSTS header',
            )}
        >
          Preset: Strip HSTS
        </button>
        <button
          type="button"
          @click=${() =>
            this._applyPreset(
              'request',
              'header',
              '',
              'X-Wapty-Test: 1',
              'Inject custom request header',
            )}
        >
          Preset: Inject Header
        </button>
      </div>

      <form class="form" @submit=${this._add}>
        <select
          aria-label="Rewrite phase"
          .value=${this.phase}
          @change=${(e: Event) => {
            this.phase = (e.target as HTMLSelectElement).value as
              | 'request'
              | 'response';
          }}
        >
          <option value="request">Request</option>
          <option value="response">Response</option>
        </select>
        <select
          aria-label="Rewrite target"
          .value=${this.target}
          @change=${(e: Event) => {
            this.target = (e.target as HTMLSelectElement).value as
              | 'header'
              | 'body';
          }}
        >
          <option value="header">Header</option>
          <option value="body">Body</option>
        </select>
        <input
          class="wide"
          type="text"
          aria-label="Match pattern"
          placeholder="Match (empty to add header)"
          .value=${this.matchPattern}
          @input=${(e: Event) => {
            this.matchPattern = (e.target as HTMLInputElement).value;
          }}
        />
        <input
          class="wide"
          type="text"
          aria-label="Replacement value"
          placeholder="Replace (empty to strip header)"
          .value=${this.replacement}
          @input=${(e: Event) => {
            this.replacement = (e.target as HTMLInputElement).value;
          }}
        />
        <input
          type="text"
          aria-label="Rewrite comment"
          placeholder="Comment"
          .value=${this.comment}
          @input=${(e: Event) => {
            this.comment = (e.target as HTMLInputElement).value;
          }}
        />
        <label class="check">
          <input
            type="checkbox"
            .checked=${this.isRegex}
            @change=${(e: Event) => {
              this.isRegex = (e.target as HTMLInputElement).checked;
            }}
          />
          Regex
        </label>
        <button type="submit" class="primary">Add Rule</button>
      </form>

      ${this.errorMsg
        ? html`<div class="error">${this.errorMsg}</div>`
        : ''}
      ${this.rules.length === 0
        ? html`<div class="empty">No Match &amp; Replace rules configured.</div>`
        : html`
            <table>
              <thead>
                <tr>
                  <th>Enabled</th>
                  <th>Phase</th>
                  <th>Target</th>
                  <th>Regex</th>
                  <th>Match</th>
                  <th>Replace</th>
                  <th>Comment</th>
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
                          aria-label="Enable rewrite rule ${r.ID}"
                          .checked=${r.Enabled}
                          @change=${(e: Event) =>
                            this._toggle(
                              r.ID,
                              (e.target as HTMLInputElement).checked,
                            )}
                        />
                      </td>
                      <td><span class="pill ${r.Phase}">${r.Phase}</span></td>
                      <td><span class="pill target">${r.Target}</span></td>
                      <td>${r.IsRegex ? 'Yes' : 'No'}</td>
                      <td><code>${r.MatchPattern || '(add)'}</code></td>
                      <td><code>${r.Replacement || '(strip)'}</code></td>
                      <td>${r.Comment}</td>
                      <td>
                        <button
                          type="button"
                          class="danger"
                          @click=${() => this._delete(r.ID)}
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
