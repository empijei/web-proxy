import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import { SSEController } from './model/api-client-sse.js';
import {
  FINDINGS_EVENTS_PATH,
  Finding,
  FindingSeverity,
  FindingStatus,
  FindingsSnapshot,
  createFinding,
  deleteFinding,
  updateFinding,
} from './model/collab-api.js';

const SEVERITIES: FindingSeverity[] = [
  'critical',
  'high',
  'medium',
  'low',
  'info',
];
const STATUSES: FindingStatus[] = ['open', 'confirmed', 'false_positive'];

@customElement('wapty-findings-view')
export class WaptyFindingsView extends LitElement {
  @property({ type: Boolean }) autoConnect = true;

  @state() private version = 0;

  @state() private findings: Finding[] = [];

  @state() private severityFilter = '';

  @state() private statusFilter = '';

  @state() private showForm = false;

  @state() private titleInput = '';

  @state() private severityInput: FindingSeverity = 'medium';

  @state() private summaryInput = '';

  @state() private evidenceInput = '';

  @state() private errorMsg = '';

  private sse?: SSEController<FindingsSnapshot, Record<string, never>>;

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
    .toolbar select,
    .form input,
    .form select,
    .form textarea,
    .card select {
      font-size: 13px;
      padding: 5px 8px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      font-family: inherit;
    }
    button {
      font-family: inherit;
      font-size: 12.5px;
      padding: 5px 11px;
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
    .spacer {
      flex: 1;
    }
    .count-label {
      font-size: 12px;
      color: var(--wapty-text-muted, #475569);
      font-weight: 500;
    }
    .form {
      display: flex;
      flex-direction: column;
      gap: 8px;
      padding: 12px 16px;
      background: var(--wapty-surface, #ffffff);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
    }
    .form-row {
      display: flex;
      gap: 8px;
      flex-wrap: wrap;
    }
    .form-row input.title {
      flex: 1 1 260px;
    }
    .error-banner {
      padding: 6px 12px;
      background: var(--wapty-danger-bg, #fef2f2);
      color: var(--wapty-danger, #b91c1c);
      font-size: 12px;
      border-bottom: 1px solid var(--wapty-danger-border, #fca5a5);
    }
    .list {
      flex: 1;
      overflow: auto;
      padding: 16px;
      display: flex;
      flex-direction: column;
      gap: 10px;
    }
    .card {
      background: var(--wapty-surface, #ffffff);
      border: 1px solid var(--wapty-border, #e2e8f0);
      border-left: 4px solid #64748b;
      border-radius: 6px;
      padding: 14px 16px;
      display: flex;
      flex-direction: column;
      gap: 8px;
      box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04);
    }
    .card.border-critical {
      border-left-color: #b91c1c;
    }
    .card.border-high {
      border-left-color: #dc2626;
    }
    .card.border-medium {
      border-left-color: #d97706;
    }
    .card.border-low {
      border-left-color: #2563eb;
    }
    .card.border-info {
      border-left-color: #475569;
    }
    .card-top {
      display: flex;
      align-items: center;
      gap: 8px;
      flex-wrap: wrap;
    }
    .card-title {
      font-weight: 700;
      font-size: 14.5px;
      color: var(--wapty-text, #0f172a);
    }
    .sev-pill {
      font-size: 11px;
      font-weight: 700;
      text-transform: uppercase;
      padding: 2px 8px;
      border-radius: 4px;
      letter-spacing: 0.03em;
    }
    .sev-critical {
      background: #991b1b;
      color: #ffffff;
    }
    .sev-high {
      background: #c2410c;
      color: #ffffff;
    }
    .sev-medium {
      background: #b45309;
      color: #ffffff;
    }
    .sev-low {
      background: #1d4ed8;
      color: #ffffff;
    }
    .sev-info {
      background: #475569;
      color: #ffffff;
    }
    .author-pill {
      font-size: 11px;
      padding: 2px 8px;
      border-radius: 999px;
      background: var(--wapty-pill-blue-bg, #dbeafe);
      color: var(--wapty-pill-blue-text, #1e40af);
      font-weight: 600;
    }
    .author-pill.agent {
      background: var(--wapty-pill-purple-bg, #ede9fe);
      color: var(--wapty-pill-purple-text, #5b21b6);
    }
    .summary {
      margin: 0;
      font-size: 13px;
      line-height: 1.5;
      color: var(--wapty-text-secondary, #334155);
      white-space: pre-wrap;
    }
    .card-footer {
      display: flex;
      align-items: center;
      gap: 6px;
      flex-wrap: wrap;
      padding-top: 2px;
    }
    .evidence-btn {
      font-size: 12px;
      padding: 3px 9px;
      background: var(--wapty-surface-alt, #f8fafc);
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      color: var(--wapty-accent, #1d4ed8);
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
    if (!this.sse) {
      this.sse = new SSEController<FindingsSnapshot, Record<string, never>>(
        this,
        '',
        FINDINGS_EVENTS_PATH,
        {},
        {
          autoConnect: this.autoConnect,
          onValue: snap => this._applySnapshot(snap),
        },
      );
      if (this.autoConnect) {
        this.sse.connect();
      }
    }
  }

  private _applySnapshot(snap: FindingsSnapshot) {
    if (snap.Version < this.version) return;
    this.version = snap.Version;
    this.findings = snap.Findings || [];
    const openCount = this.findings.filter(f => f.Status === 'open').length;
    this.dispatchEvent(
      new CustomEvent<{ openCount: number }>('findings-count-change', {
        detail: { openCount },
        bubbles: true,
        composed: true,
      }),
    );
  }

  private get _filtered(): Finding[] {
    return this.findings.filter(f => {
      if (this.severityFilter && f.Severity !== this.severityFilter) {
        return false;
      }
      if (this.statusFilter && f.Status !== this.statusFilter) {
        return false;
      }
      return true;
    });
  }

  private async _create(e: Event) {
    e.preventDefault();
    this.errorMsg = '';
    const evidence = this.evidenceInput
      .split(',')
      .map(s => parseInt(s.trim(), 10))
      .filter(n => !Number.isNaN(n) && n > 0);
    try {
      await createFinding({
        Title: this.titleInput.trim(),
        Severity: this.severityInput,
        Summary: this.summaryInput.trim(),
        EvidenceIDs: evidence,
        Author: 'human',
      });
      this.titleInput = '';
      this.summaryInput = '';
      this.evidenceInput = '';
      this.showForm = false;
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to create finding';
    }
  }

  private async _setStatus(id: number, status: FindingStatus) {
    this.errorMsg = '';
    try {
      await updateFinding({ ID: id, Status: status });
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to update finding';
    }
  }

  private async _delete(id: number) {
    this.errorMsg = '';
    try {
      await deleteFinding({ ID: id });
    } catch (err) {
      this.errorMsg =
        err instanceof Error ? err.message : 'Failed to delete finding';
    }
  }

  private _jumpToEvidence(id: number) {
    this.dispatchEvent(
      new CustomEvent<{ roundTripID: number }>('jump-to-history', {
        detail: { roundTripID: id },
        bubbles: true,
        composed: true,
      }),
    );
  }

  private _sendToRepeater(f: Finding) {
    const firstID = f.EvidenceIDs?.[0];
    this.dispatchEvent(
      new CustomEvent<{
        sourceRoundTripID?: number;
        rawRequest?: string;
        name: string;
      }>('send-to-repeater', {
        detail: {
          sourceRoundTripID: firstID,
          rawRequest: f.ReproRequest || undefined,
          name: `Finding #${f.ID}: ${f.Title.slice(0, 20)}`,
        },
        bubbles: true,
        composed: true,
      }),
    );
  }

  render() {
    const items = this._filtered;
    return html`
      <div class="toolbar">
        <select
          aria-label="Filter findings by severity"
          .value=${this.severityFilter}
          @change=${(e: Event) => {
            this.severityFilter = (e.target as HTMLSelectElement).value;
          }}
        >
          <option value="">All severities</option>
          ${SEVERITIES.map(s => html`<option value="${s}">${s}</option>`)}
        </select>
        <select
          aria-label="Filter findings by status"
          .value=${this.statusFilter}
          @change=${(e: Event) => {
            this.statusFilter = (e.target as HTMLSelectElement).value;
          }}
        >
          <option value="">All statuses</option>
          ${STATUSES.map(s => html`<option value="${s}">${s}</option>`)}
        </select>
        <button
          type="button"
          class="primary"
          @click=${() => {
            this.showForm = !this.showForm;
          }}
        >
          ${this.showForm ? 'Cancel' : '+ New Finding'}
        </button>
        <span class="spacer"></span>
        <span class="count-label"
          >${items.length} / ${this.findings.length} findings</span
        >
      </div>

      ${this.showForm
        ? html`
            <form class="form" @submit=${this._create}>
              <div class="form-row">
                <input
                  class="title"
                  type="text"
                  required
                  aria-label="Finding title"
                  placeholder="Finding title (e.g. IDOR on /api/users)"
                  .value=${this.titleInput}
                  @input=${(e: Event) => {
                    this.titleInput = (e.target as HTMLInputElement).value;
                  }}
                />
                <select
                  aria-label="Finding severity"
                  .value=${this.severityInput}
                  @change=${(e: Event) => {
                    this.severityInput = (e.target as HTMLSelectElement)
                      .value as FindingSeverity;
                  }}
                >
                  ${SEVERITIES.map(
                    s => html`<option value="${s}">${s}</option>`,
                  )}
                </select>
                <input
                  type="text"
                  aria-label="Evidence RoundTrip IDs"
                  placeholder="Evidence IDs (e.g. 1, 2)"
                  .value=${this.evidenceInput}
                  @input=${(e: Event) => {
                    this.evidenceInput = (e.target as HTMLInputElement).value;
                  }}
                />
              </div>
              <textarea
                rows="2"
                aria-label="Finding summary"
                placeholder="Summary and reproduction notes..."
                .value=${this.summaryInput}
                @input=${(e: Event) => {
                  this.summaryInput = (e.target as HTMLTextAreaElement).value;
                }}
              ></textarea>
              <div>
                <button type="submit" class="primary">Save Finding</button>
              </div>
            </form>
          `
        : ''}
      ${this.errorMsg
        ? html`<div class="error-banner">${this.errorMsg}</div>`
        : ''}

      <div class="list">
        ${items.length === 0
          ? html`<div class="empty">
              No findings logged yet. Findings reported manually or by AI agents
              via MCP appear here in real time.
            </div>`
          : items.map(
              f => html`
                <div class="card border-${f.Severity}">
                  <div class="card-top">
                    <span class="sev-pill sev-${f.Severity}"
                      >${f.Severity}</span
                    >
                    <span class="card-title">#${f.ID} ${f.Title}</span>
                    <span
                      class="author-pill ${f.Author.startsWith('agent:')
                        ? 'agent'
                        : ''}"
                      >${f.Author}</span
                    >
                    <span class="spacer"></span>
                    <select
                      aria-label="Status for finding ${f.ID}"
                      .value=${f.Status}
                      @change=${(e: Event) =>
                        this._setStatus(
                          f.ID,
                          (e.target as HTMLSelectElement)
                            .value as FindingStatus,
                        )}
                    >
                      ${STATUSES.map(
                        s => html`<option value="${s}">${s}</option>`,
                      )}
                    </select>
                    <button
                      type="button"
                      class="danger"
                      @click=${() => this._delete(f.ID)}
                    >
                      Delete
                    </button>
                  </div>
                  ${f.Summary ? html`<p class="summary">${f.Summary}</p>` : ''}
                  <div class="card-footer">
                    ${(f.EvidenceIDs || []).map(
                      id => html`
                        <button
                          type="button"
                          class="evidence-btn"
                          @click=${() => this._jumpToEvidence(id)}
                        >
                          Inspect #${id}
                        </button>
                      `,
                    )}
                    ${(f.EvidenceIDs && f.EvidenceIDs.length > 0) ||
                    f.ReproRequest
                      ? html`
                          <button
                            type="button"
                            class="evidence-btn"
                            @click=${() => this._sendToRepeater(f)}
                          >
                            Send to Repeater
                          </button>
                        `
                      : ''}
                  </div>
                </div>
              `,
            )}
      </div>
    `;
  }
}
