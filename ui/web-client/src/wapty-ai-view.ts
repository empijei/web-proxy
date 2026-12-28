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

  @property({ attribute: false }) externalGuardrails: AgentGuardrails | null =
    null;

  @state() private guardrails: AgentGuardrails = {
    ActiveRequestsEnabled: true,
    EnforceScope: true,
    MaxRequestsPerMin: 60,
    RequireApprovalForMutating: false,
  };

  @state() private savedNotice = '';

  @state() private errorMsg = '';

  @state() private copiedKey = '';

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
    h2,
    h3 {
      margin: 0 0 4px 0;
      color: var(--wapty-text, #0f172a);
    }
    h2 {
      font-size: 16px;
    }
    h3 {
      font-size: 14px;
    }
    .card {
      border: 1px solid var(--wapty-border, #e2e8f0);
      border-radius: 8px;
      padding: 16px;
      background: var(--wapty-surface, #ffffff);
      display: flex;
      flex-direction: column;
      gap: 10px;
      box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04);
    }
    label.check {
      display: flex;
      align-items: center;
      gap: 8px;
      font-size: 13px;
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
    }
    .row {
      display: flex;
      align-items: center;
      gap: 10px;
      flex-wrap: wrap;
      font-size: 13px;
      color: var(--wapty-text, #0f172a);
    }
    .url-code {
      font-family: var(--wapty-font-mono, monospace);
      font-size: 12.5px;
      padding: 3px 8px;
      border-radius: 4px;
      background: var(--wapty-surface-alt, #f8fafc);
      border: 1px solid var(--wapty-border, #e2e8f0);
    }
    input[type='number'] {
      width: 90px;
      padding: 5px 8px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      border-radius: 5px;
      font-size: 13px;
    }
    button {
      font-family: inherit;
      font-size: 12.5px;
      padding: 5px 12px;
      border: 1px solid var(--wapty-accent, #1d4ed8);
      border-radius: 5px;
      background: var(--wapty-accent, #1d4ed8);
      color: #ffffff;
      cursor: pointer;
      font-weight: 600;
    }
    button:hover {
      background: var(--wapty-accent-hover, #1e40af);
    }
    button.secondary {
      background: var(--wapty-surface-alt, #f8fafc);
      border-color: var(--wapty-border-strong, #cbd5e1);
      color: var(--wapty-text, #0f172a);
      font-size: 12px;
      padding: 3px 9px;
    }
    button.secondary:hover {
      background: var(--wapty-surface-hover, #f1f5f9);
    }
    pre {
      margin: 0;
      padding: 12px 14px;
      background: var(--wapty-code-bg, #0f172a);
      color: var(--wapty-code-text, #e2e8f0);
      border-radius: 6px;
      font-family: var(--wapty-font-mono, monospace);
      font-size: 12px;
      line-height: 1.5;
      overflow-x: auto;
    }
    .notice {
      font-size: 12px;
      color: var(--wapty-success, #15803d);
      font-weight: 600;
    }
    .error {
      font-size: 12px;
      color: var(--wapty-danger, #b91c1c);
      font-weight: 600;
    }
    ul {
      margin: 0;
      padding-left: 18px;
      font-size: 13px;
      color: var(--wapty-text-secondary, #334155);
      line-height: 1.7;
    }
  `;

  willUpdate(changed: Map<string, unknown>) {
    if (changed.has('externalGuardrails') && this.externalGuardrails) {
      this.guardrails = { ...this.externalGuardrails };
    }
  }

  connectedCallback() {
    super.connectedCallback();
    if (this.autoLoad) {
      void this.refresh();
    }
  }

  private _emitGuardrails() {
    this.dispatchEvent(
      new CustomEvent<AgentGuardrails>('guardrails-change', {
        detail: { ...this.guardrails },
        bubbles: true,
        composed: true,
      }),
    );
  }

  async refresh() {
    this.errorMsg = '';
    try {
      this.guardrails = await getAgentGuardrails({});
      this._emitGuardrails();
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
      this._emitGuardrails();
      this.savedNotice = 'Saved';
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to save guardrails';
    }
  }

  private async _copy(text: string, key: string) {
    try {
      await navigator.clipboard.writeText(text);
      this.copiedKey = key;
      window.setTimeout(() => {
        if (this.copiedKey === key) this.copiedKey = '';
      }, 1500);
    } catch {
      this.copiedKey = '';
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
          <code class="url-code">${mcpURL}</code>
          <button
            type="button"
            class="secondary"
            @click=${() => this._copy(mcpURL, 'url')}
          >
            ${this.copiedKey === 'url' ? 'Copied' : 'Copy URL'}
          </button>
        </div>
        <div class="row">
          <strong>Stdio MCP Config:</strong>
          <button
            type="button"
            class="secondary"
            @click=${() => this._copy(mcpConfigSnippet, 'cfg')}
          >
            ${this.copiedKey === 'cfg' ? 'Copied' : 'Copy JSON'}
          </button>
        </div>
        <pre>${mcpConfigSnippet}</pre>
      </div>

      <div class="card">
        <h3>Available MCP Tools &amp; CLI</h3>
        <ul>
          <li>
            <code>get_sitemap</code>, <code>search_history</code>,
            <code>get_entry</code>, <code>diff_entries</code>,
            <code>list_scope</code>, <code>list_findings</code>,
            <code>list_rewrite_rules</code> — context-efficient read tools
          </li>
          <li>
            <code>replay_request</code>, <code>fuzz_request</code>,
            <code>add_rewrite_rule</code>, <code>send_to_repeater</code>,
            <code>annotate_entry</code>, <code>report_finding</code> — guarded
            active testing &amp; live collaboration
          </li>
          <li>
            CLI: <code>wapty history search --json</code>,
            <code>wapty sitemap --json</code>,
            <code>wapty replay -from 1 --json</code>,
            <code>wapty findings list --json</code>,
            <code>wapty export har</code>, <code>wapty export report</code>,
            <code>wapty browser</code>
          </li>
        </ul>
      </div>
    `;
  }
}
