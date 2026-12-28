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
    .toolbar select,
    .form input,
    .form select,
    .form textarea {
      font-size: 13px;
      padding: 5px 8px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #ffffff;
      color: #102a43;
      font-family: inherit;
    }
    button {
      font-size: 13px;
      padding: 5px 10px;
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
    .spacer {
      flex: 1;
    }
    .form {
      display: flex;
      flex-direction: column;
      gap: 8px;
      padding: 12px;
      background: #ffffff;
      border-bottom: 1px solid #d9e2ec;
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
      background: #ffebee;
      color: #b71c1c;
      font-size: 12px;
      border-bottom: 1px solid #ffcdd2;
    }
    .list {
      flex: 1;
      overflow: auto;
      padding: 12px;
      display: flex;
      flex-direction: column;
      gap: 10px;
    }
    .card {
      background: #ffffff;
      border: 1px solid #d9e2ec;
      border-radius: 6px;
      padding: 12px 14px;
      display: flex;
      flex-direction: column;
      gap: 8px;
    }
    .card-top {
      display: flex;
      align-items: center;
      gap: 8px;
      flex-wrap: wrap;
    }
    .card-title {
      font-weight: 700;
      font-size: 14px;
      color: #102a43;
    }
    .sev-pill {
      font-size: 11px;
      font-weight: 700;
      text-transform: uppercase;
      padding: 2px 7px;
      border-radius: 4px;
    }
    .sev-critical {
      background: #b71c1c;
      color: #ffffff;
    }
    .sev-high {
      background: #d84315;
      color: #ffffff;
    }
    .sev-medium {
      background: #f57c00;
      color: #ffffff;
    }
    .sev-low {
      background: #1565c0;
      color: #ffffff;
    }
    .sev-info {
      background: #486581;
      color: #ffffff;
    }
    .author-pill {
      font-size: 11px;
      padding: 2px 6px;
      border-radius: 10px;
      background: #e3f2fd;
      color: #0d47a1;
      font-weight: 600;
    }
    .author-pill.agent {
      background: #ede7f6;
      color: #4527a0;
    }
    .summary {
      margin: 0;
      font-size: 13px;
      color: #243b53;
      white-space: pre-wrap;
    }
    .card-footer {
      display: flex;
      align-items: center;
      gap: 6px;
      flex-wrap: wrap;
    }
    .evidence-btn {
      font-size: 12px;
      padding: 3px 8px;
      background: #f0f4f8;
      border: 1px solid #bcccdc;
      color: #0d47a1;
    }
    .empty {
      color: #486581;
      font-size: 13px;
      padding: 16px;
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
        <span style="font-size:12px;color:#486581;"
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
                <div class="card">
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
