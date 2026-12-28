import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import {
  AgentGuardrails,
  MCP_PATH,
  getAgentGuardrails,
  setAgentGuardrails,
} from './model/collab-api.js';

@customElement('wapty-ai-view')
export class WaptyAIView extends LitElement {
  @property({ type: Boolean }) autoLoad = true;

  @state() private guardrails: AgentGuardrails = {
    ActiveRequestsEnabled: true,
    EnforceScope: true,
    MaxRequestsPerMin: 60,
    RequireApprovalForMutating: false,
  };

  @state() private savedNotice = '';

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
    h2,
    h3 {
      margin: 0 0 6px 0;
      color: #102a43;
    }
    h2 {
      font-size: 16px;
    }
    h3 {
      font-size: 14px;
    }
    .card {
      border: 1px solid #d9e2ec;
      border-radius: 6px;
      padding: 14px;
      background: #f8fafc;
      display: flex;
      flex-direction: column;
      gap: 10px;
    }
    label.check {
      display: flex;
      align-items: center;
      gap: 8px;
      font-size: 13px;
      color: #102a43;
    }
    .row {
      display: flex;
      align-items: center;
      gap: 10px;
      flex-wrap: wrap;
      font-size: 13px;
      color: #102a43;
    }
    input[type='number'] {
      width: 90px;
      padding: 4px 8px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      font-size: 13px;
    }
    button {
      font-size: 13px;
      padding: 5px 12px;
      border: 1px solid #102a43;
      border-radius: 4px;
      background: #102a43;
      color: #ffffff;
      cursor: pointer;
      font-weight: 600;
    }
    pre {
      margin: 0;
      padding: 10px;
      background: #102a43;
      color: #f0f4f8;
      border-radius: 4px;
      font-size: 12px;
      overflow-x: auto;
    }
    .notice {
      font-size: 12px;
      color: #1b5e20;
      font-weight: 600;
    }
    .error {
      font-size: 12px;
      color: #b71c1c;
      font-weight: 600;
    }
    ul {
      margin: 0;
      padding-left: 18px;
      font-size: 13px;
      color: #243b53;
      line-height: 1.6;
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
      this.guardrails = await getAgentGuardrails({});
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to load agent guardrails';
    }
  }

  private async _save(next: AgentGuardrails) {
    this.errorMsg = '';
    this.savedNotice = '';
    try {
      this.guardrails = await setAgentGuardrails(next);
      this.savedNotice = 'Saved';
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to save guardrails';
    }
  }

  render() {
    const origin =
      typeof window !== 'undefined'
        ? window.location.origin
        : 'http://127.0.0.1:8080';
    const mcpURL = `${origin}${MCP_PATH}`;
    const mcpConfigSnippet = JSON.stringify(
      {
        mcpServers: {
          wapty: {
            command: 'wapty',
            args: ['mcp', '-ui', origin],
          },
        },
      },
      null,
      2,
    );

    return html`
      <div>
        <h2>AI Agent Integration (MCP & CLI)</h2>
      </div>

      <div class="card">
        <h3>Agent Guardrails</h3>
        <label class="check">
          <input
            type="checkbox"
            .checked=${this.guardrails.ActiveRequestsEnabled}
            @change=${(e: Event) =>
              this._save({
                ...this.guardrails,
                ActiveRequestsEnabled: (e.target as HTMLInputElement).checked,
              })}
          />
          Allow AI agents to execute active HTTP replay requests
        </label>
        <label class="check">
          <input
            type="checkbox"
            .checked=${this.guardrails.EnforceScope}
            @change=${(e: Event) =>
              this._save({
                ...this.guardrails,
                EnforceScope: (e.target as HTMLInputElement).checked,
              })}
          />
          Enforce Target Scope on all agent requests (recommended)
        </label>
        <label class="check">
          <input
            type="checkbox"
            .checked=${this.guardrails.RequireApprovalForMutating}
            @change=${(e: Event) =>
              this._save({
                ...this.guardrails,
                RequireApprovalForMutating: (e.target as HTMLInputElement)
                  .checked,
              })}
          />
          Hold agent mutating requests (POST/PUT/PATCH/DELETE) in Intercept
          queue for human approval
        </label>
        <div class="row">
          <label for="rate-limit">Max agent requests / minute:</label>
          <input
            id="rate-limit"
            type="number"
            min="0"
            .value=${String(this.guardrails.MaxRequestsPerMin)}
            @input=${(e: Event) => {
              const v = parseInt((e.target as HTMLInputElement).value, 10);
              this.guardrails = {
                ...this.guardrails,
                MaxRequestsPerMin: Number.isNaN(v) ? 0 : v,
              };
            }}
          />
          <button
            type="button"
            @click=${() => this._save(this.guardrails)}
          >
            Save Guardrails
          </button>
          ${this.savedNotice
            ? html`<span class="notice">${this.savedNotice}</span>`
            : ''}
          ${this.errorMsg
            ? html`<span class="error">${this.errorMsg}</span>`
            : ''}
        </div>
      </div>

      <div class="card">
        <h3>MCP Endpoints</h3>
        <div class="row">
          <strong>Streamable HTTP:</strong>
          <code>${mcpURL}</code>
        </div>
        <div class="row"><strong>Stdio MCP Config:</strong></div>
        <pre>${mcpConfigSnippet}</pre>
      </div>

      <div class="card">
        <h3>Available MCP Tools & CLI</h3>
        <ul>
          <li>
            <code>get_sitemap</code>, <code>search_history</code>,
            <code>get_entry</code>, <code>list_scope</code>,
            <code>list_findings</code> — context-efficient read tools
          </li>
          <li>
            <code>replay_request</code>, <code>send_to_repeater</code>,
            <code>annotate_entry</code>, <code>report_finding</code> — guarded
            active testing & live collaboration
          </li>
          <li>
            CLI: <code>wapty history search --json</code>,
            <code>wapty sitemap --json</code>,
            <code>wapty replay --from 1 --json</code>,
            <code>wapty findings list --json</code>
          </li>
        </ul>
      </div>
    `;
  }
}
