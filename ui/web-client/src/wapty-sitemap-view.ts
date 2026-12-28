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
      background: #f8fafc;
      box-sizing: border-box;
      overflow: hidden;
    }
    .toolbar {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
      background: #ffffff;
      border-bottom: 1px solid #d9e2ec;
      flex-wrap: wrap;
    }
    .toolbar input[type='text'] {
      font-size: 13px;
      padding: 5px 8px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      min-width: 200px;
    }
    button {
      font-size: 12px;
      padding: 4px 10px;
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
    label.check {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      font-size: 13px;
      color: #243b53;
    }
    .notice {
      font-size: 12px;
      color: #1b5e20;
      font-weight: 600;
    }
    .error {
      padding: 6px 12px;
      background: #ffebee;
      color: #b71c1c;
      font-size: 12px;
    }
    .tree {
      flex: 1;
      overflow: auto;
      padding: 12px;
      display: flex;
      flex-direction: column;
      gap: 12px;
    }
    .host-group {
      background: #ffffff;
      border: 1px solid #d9e2ec;
      border-radius: 6px;
      overflow: hidden;
    }
    .host-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 8px 12px;
      background: #f0f4f8;
      border-bottom: 1px solid #d9e2ec;
      gap: 8px;
    }
    .host-name {
      font-weight: 700;
      font-size: 14px;
      color: #102a43;
    }
    .host-actions {
      display: flex;
      gap: 6px;
    }
    .ep-row {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 6px 12px;
      border-bottom: 1px solid #f0f4f8;
      font-size: 13px;
      flex-wrap: wrap;
    }
    .ep-path {
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
      font-weight: 600;
      color: #102a43;
    }
    .pill {
      font-size: 11px;
      padding: 1px 6px;
      border-radius: 3px;
      background: #e3f2fd;
      color: #0d47a1;
      font-weight: 600;
    }
    .params {
      font-size: 12px;
      color: #486581;
    }
    .spacer {
      flex: 1;
    }
    .empty {
      color: #486581;
      font-size: 13px;
      padding: 16px;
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

  render() {
    return html`
      <div class="toolbar">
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
        <button type="button" class="primary" @click=${() => this.refresh()}>
          Refresh
        </button>
        ${this.notice ? html`<span class="notice">${this.notice}</span>` : ''}
      </div>
      ${this.errorMsg
        ? html`<div class="error">${this.errorMsg}</div>`
        : ''}
      <div class="tree">
        ${this.hosts.length === 0
          ? html`<div class="empty">
              No hosts recorded yet. Browse through the proxy and click Refresh.
            </div>`
          : this.hosts.map(host => {
              const hostEps = this.endpoints.filter(ep => ep.Host === host);
              return html`
                <div class="host-group">
                  <div class="host-header">
                    <span class="host-name"
                      >${host} (${hostEps.length} endpoints)</span
                    >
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
                          m => html`<span class="pill">${m}</span>`,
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
