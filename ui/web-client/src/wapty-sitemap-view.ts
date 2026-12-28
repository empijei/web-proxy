import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import { SitemapEndpoint, fetchSitemap } from './model/mvp5-api.js';
import { addScopeRule } from './model/scope-api.js';

@customElement('wapty-sitemap-view')
export class WaptySitemapView extends LitElement {
  @property({ type: Boolean }) autoLoad = true;

  @state() private hosts: string[] = [];

  @state() private endpoints: SitemapEndpoint[] = [];

  @state() private hostFilter = '';

  @state() private inScopeOnly = false;

  @state() private notice = '';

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
      overflow: hidden;
    }
    .toolbar {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
      background: var(--wapty-surface, #ffffff);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      flex-wrap: wrap;
    }
    .toolbar input[type='text'] {
      font-family: inherit;
      font-size: 13px;
      padding: 5px 9px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      min-width: 220px;
    }
    button {
      font-family: inherit;
      font-size: 12px;
      padding: 5px 10px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface-alt, #f8fafc);
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
      font-weight: 600;
      transition: background 0.15s;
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
    label.check {
      display: inline-flex;
      align-items: center;
      gap: 5px;
      font-size: 12.5px;
      color: var(--wapty-text-secondary, #334155);
      cursor: pointer;
    }
    .notice {
      font-size: 12px;
      color: var(--wapty-success, #15803d);
      font-weight: 600;
    }
    .error {
      padding: 6px 12px;
      background: var(--wapty-danger-bg, #fef2f2);
      color: var(--wapty-danger, #b91c1c);
      font-size: 12px;
    }
    .tree {
      flex: 1;
      overflow: auto;
      padding: 16px;
      display: flex;
      flex-direction: column;
      gap: 12px;
    }
    .host-group {
      background: var(--wapty-surface, #ffffff);
      border: 1px solid var(--wapty-border, #e2e8f0);
      border-radius: 8px;
      overflow: hidden;
      box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04);
    }
    .host-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 9px 14px;
      background: var(--wapty-surface-alt, #f8fafc);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      gap: 8px;
    }
    .host-name {
      font-weight: 700;
      font-size: 13.5px;
      color: var(--wapty-text, #0f172a);
      display: inline-flex;
      align-items: center;
      gap: 8px;
    }
    .host-count {
      font-size: 11px;
      font-weight: 600;
      padding: 1px 7px;
      border-radius: 999px;
      background: var(--wapty-surface, #ffffff);
      border: 1px solid var(--wapty-border, #e2e8f0);
      color: var(--wapty-text-muted, #475569);
    }
    .host-actions {
      display: flex;
      gap: 6px;
    }
    .ep-row {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 8px 14px;
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      font-size: 13px;
      flex-wrap: wrap;
      transition: background 0.1s;
    }
    .ep-row:last-child {
      border-bottom: none;
    }
    .ep-row:hover {
      background: var(--wapty-row-hover, #eff6ff);
    }
    .ep-path {
      font-family: var(--wapty-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
      font-weight: 600;
      font-size: 12.5px;
      color: var(--wapty-text, #0f172a);
    }
    .pill {
      font-size: 11px;
      padding: 1px 6px;
      border-radius: 4px;
      background: var(--wapty-pill-blue-bg, #dbeafe);
      color: var(--wapty-pill-blue-text, #1e40af);
      font-weight: 700;
    }
    .pill.m-POST {
      background: var(--wapty-pill-green-bg, #dcfce7);
      color: var(--wapty-pill-green-text, #166534);
    }
    .pill.m-PUT,
    .pill.m-PATCH {
      background: var(--wapty-pill-amber-bg, #fef3c7);
      color: var(--wapty-pill-amber-text, #92400e);
    }
    .pill.m-DELETE {
      background: var(--wapty-pill-red-bg, #fee2e2);
      color: var(--wapty-pill-red-text, #991b1b);
    }
    .params {
      font-size: 12px;
      color: var(--wapty-text-muted, #475569);
    }
    .spacer {
      flex: 1;
    }
    .empty {
      color: var(--wapty-text-muted, #475569);
      background: var(--wapty-surface, #ffffff);
      border: 1px dashed var(--wapty-border-strong, #cbd5e1);
      border-radius: 8px;
      font-size: 13px;
      padding: 32px 24px;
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
      const res = await fetchSitemap({
        Host: this.hostFilter.trim(),
        InScopeOnly: this.inScopeOnly,
      });
      this.hosts = res.Hosts || [];
      this.endpoints = res.Endpoints || [];
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to load site map';
    }
  }

  private async _addScope(host: string, pathPrefix: string, exclude: boolean) {
    this.errorMsg = '';
    this.notice = '';
    try {
      await addScopeRule({
        Exclude: exclude,
        Scheme: '',
        HostPattern: host,
        PathPrefix: pathPrefix,
      });
      this.notice = `${exclude ? 'Excluded' : 'Included'} ${host}${pathPrefix || ''}`;
      this.dispatchEvent(
        new CustomEvent('scope-refresh', { bubbles: true, composed: true }),
      );
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to update scope';
    }
  }

  private _inspect(id: number) {
    this.dispatchEvent(
      new CustomEvent<{ roundTripID: number }>('jump-to-history', {
        detail: { roundTripID: id },
        bubbles: true,
        composed: true,
      }),
    );
  }

  private _onSubmit = (e: Event) => {
    e.preventDefault();
    void this.refresh();
  };

  render() {
    const q = this.hostFilter.trim().toLowerCase();
    const visibleHosts = q
      ? this.hosts.filter(h => h.toLowerCase().includes(q))
      : this.hosts;

    return html`
      <form class="toolbar" @submit=${this._onSubmit}>
        <input
          type="text"
          aria-label="Filter site map by host"
          placeholder="Filter host..."
          .value=${this.hostFilter}
          @input=${(e: Event) => {
            this.hostFilter = (e.target as HTMLInputElement).value;
          }}
        />
        <label class="check">
          <input
            type="checkbox"
            .checked=${this.inScopeOnly}
            @change=${(e: Event) => {
              this.inScopeOnly = (e.target as HTMLInputElement).checked;
              void this.refresh();
            }}
          />
          In-scope only
        </label>
        <button type="submit" class="primary">Refresh</button>
        ${this.hostFilter
          ? html`<button
              type="button"
              @click=${() => {
                this.hostFilter = '';
                void this.refresh();
              }}
            >
              Clear
            </button>`
          : ''}
        ${this.notice ? html`<span class="notice">${this.notice}</span>` : ''}
      </form>
      ${this.errorMsg
        ? html`<div class="error">${this.errorMsg}</div>`
        : ''}
      <div class="tree">
        ${visibleHosts.length === 0
          ? html`<div class="empty">
              ${this.hosts.length > 0
                ? 'No hosts match your filter.'
                : 'No hosts recorded yet. Browse through the proxy and click Refresh.'}
            </div>`
          : visibleHosts.map(host => {
              const hostEps = this.endpoints.filter(ep => ep.Host === host);
              return html`
                <div class="host-group">
                  <div class="host-header">
                    <span class="host-name">
                      ${host}
                      <span class="host-count"
                        >${hostEps.length} endpoints</span
                      >
                    </span>
                    <div class="host-actions">
                      <button
                        type="button"
                        @click=${() => this._addScope(host, '', false)}
                      >
                        + Include Host
                      </button>
                      <button
                        type="button"
                        class="danger"
                        @click=${() => this._addScope(host, '', true)}
                      >
                        − Exclude Host
                      </button>
                    </div>
                  </div>
                  ${hostEps.map(
                    ep => html`
                      <div class="ep-row">
                        <span class="ep-path">${ep.Path || '/'}</span>
                        ${(ep.Methods || []).map(
                          m => html`<span class="pill m-${m}">${m}</span>`,
                        )}
                        <span class="params"
                          >status: ${(ep.StatusCodes || []).join(', ')} ·
                          hits: ${ep.Count}</span
                        >
                        ${ep.QueryParams && ep.QueryParams.length > 0
                          ? html`<span class="params"
                              >params: ${ep.QueryParams.join(', ')}</span
                            >`
                          : ''}
                        <span class="spacer"></span>
                        <button
                          type="button"
                          @click=${() => this._addScope(ep.Host, ep.Path, false)}
                        >
                          + Scope
                        </button>
                        <button
                          type="button"
                          @click=${() => this._inspect(ep.LastSeenID)}
                        >
                          Inspect #${ep.LastSeenID}
                        </button>
                      </div>
                    `,
                  )}
                </div>
              `;
            })}
      </div>
    `;
  }
}
