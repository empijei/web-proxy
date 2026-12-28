import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';

import './wtk-divider.js';
import './wtk-table.js';
import './wtk-http-viewer.js';

import type { Header, RowData, RowSelectDetail } from './wtk-table.js';
import { SSEController } from './model/api-client-sse.js';
import {
  HISTORY_TRAFFIC_PATH,
  HistoryEntryResponse,
  HistoryMetadataRequest,
  HistoryMetadataResponse,
  HistorySearchRequest,
  fetchHistoryEntry,
  searchHistory,
} from './model/history-api.js';
import { ScopeRule, isInScope } from './model/scope-api.js';
import {
  ANNOTATIONS_EVENTS_PATH,
  Annotation,
  AnnotationsSnapshot,
  deleteAnnotation,
  upsertAnnotation,
} from './model/collab-api.js';

const TABLE_HEADERS: Header[] = [
  { Key: 'ID', Label: '#', Width: 64 },
  { Key: 'Method', Label: 'Method', Width: 80 },
  { Key: 'Host', Label: 'Host', Width: 210 },
  { Key: 'PathAndQuery', Label: 'Path', Width: 270 },
  { Key: 'StatusCode', Label: 'Status', Width: 76 },
  { Key: 'ContentType', Label: 'Content-Type', Width: 160 },
  { Key: 'Time', Label: 'Time', Width: 96 },
  { Key: 'ProxyName', Label: 'Proxy', Width: 130 },
  { Key: 'Edited', Label: 'Edited', Width: 80 },
  { Key: 'Tags', Label: 'Tags / Note', Width: 180 },
];

const METHODS = ['', 'GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'];
const STATUS_GROUPS = [
  { value: '', label: 'All status', min: 0, max: 0 },
  { value: '2xx', label: '2xx', min: 200, max: 299 },
  { value: '3xx', label: '3xx', min: 300, max: 399 },
  { value: '4xx', label: '4xx', min: 400, max: 499 },
  { value: '5xx', label: '5xx', min: 500, max: 599 },
];

function formatTime(iso: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleTimeString();
}

function toTableRow(m: HistoryMetadataResponse, ann?: Annotation): RowData {
  const editedFlags: string[] = [];
  if (m.RequestEdited) editedFlags.push('Req');
  if (m.ResponseEdited) editedFlags.push('Resp');
  const tagParts: string[] = [];
  if (ann?.Tags && ann.Tags.length > 0) {
    tagParts.push(ann.Tags.map(t => `[${t}]`).join(' '));
  }
  if (ann?.Note) {
    tagParts.push(ann.Note);
  }
  const color = ann?.Color ? `highlight-${ann.Color.toLowerCase()}` : '';
  return {
    ID: m.ID,
    Method: m.Method,
    Host: m.Host,
    PathAndQuery: m.PathAndQuery,
    StatusCode: m.StatusCode,
    ContentType: m.ContentType,
    Time: formatTime(m.StartedAt),
    ProxyName: m.ProxyName,
    Edited: editedFlags.join('/'),
    Tags: tagParts.join(' — '),
    _rowClass: color,
    _meta: m,
  };
}

@customElement('wapty-history-view')
export class WaptyHistoryView extends LitElement {
  @property({ type: Boolean }) autoConnect = true;

  @property({ attribute: false }) scopeRules: ScopeRule[] = [];

  @state() private liveEntries: HistoryMetadataResponse[] = [];

  @state() private searchResults: HistoryMetadataResponse[] | null = null;

  @state() private searchHasMore = false;

  @state() private searching = false;

  @state() private searchError = '';

  @state() private hostFilter = '';

  @state() private methodFilter = '';

  @state() private statusFilter = '';

  @state() private queryFilter = '';

  @state() private inScopeOnly = false;

  @state() private selectedId: number | null = null;

  @state() private selectedEntry: HistoryEntryResponse | null = null;

  @state() private entryLoading = false;

  @state() private entryError = '';

  @state() private annotationsVersion = 0;

  @state() private annotations = new Map<number, Annotation>();

  @state() private noteTagsInput = '';

  @state() private noteTextInput = '';

  @state() private noteColorInput = '';

  private readonly entryCache = new Map<number, HistoryEntryResponse>();

  private sse?: SSEController<HistoryMetadataResponse, HistoryMetadataRequest>;

  private annSSE?: SSEController<AnnotationsSnapshot, Record<string, never>>;

  static styles = css`
    :host {
      display: flex;
      flex-direction: column;
      height: 100%;
      width: 100%;
      min-height: 0;
    }
    .filter-bar {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
      background: #ffffff;
      border-bottom: 1px solid #d9e2ec;
      flex-wrap: wrap;
    }
    .filter-bar input,
    .filter-bar select {
      font-size: 13px;
      padding: 5px 8px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #ffffff;
      color: #102a43;
    }
    .filter-bar input[type='search'] {
      min-width: 220px;
      flex: 1 1 220px;
    }
    .filter-bar button {
      font-size: 13px;
      padding: 5px 10px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #f0f4f8;
      color: #102a43;
      cursor: pointer;
    }
    .filter-bar button.primary {
      background: #102a43;
      color: #ffffff;
      border-color: #102a43;
    }
    .filter-bar button:hover {
      filter: brightness(0.95);
    }
    .filter-bar label.check {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      font-size: 13px;
      color: #243b53;
      user-select: none;
    }
    .status-pill {
      margin-left: auto;
      font-size: 12px;
      color: #486581;
      display: flex;
      align-items: center;
      gap: 6px;
    }
    .dot {
      width: 8px;
      height: 8px;
      border-radius: 50%;
      background: #9fb3c8;
      display: inline-block;
    }
    .dot.open {
      background: #2e7d32;
    }
    .dot.error {
      background: #c62828;
    }
    .error-banner {
      padding: 6px 12px;
      background: #ffebee;
      color: #b71c1c;
      font-size: 12px;
      border-bottom: 1px solid #ffcdd2;
    }
    .annotate-bar {
      display: flex;
      align-items: center;
      gap: 6px;
      padding: 6px 12px;
      background: #f8fafc;
      border-bottom: 1px solid #d9e2ec;
      font-size: 12px;
      flex-wrap: wrap;
    }
    .annotate-bar input,
    .annotate-bar select {
      font-size: 12px;
      padding: 4px 6px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #ffffff;
      color: #102a43;
    }
    .annotate-bar input.note {
      flex: 1 1 200px;
    }
    .annotate-bar button {
      font-size: 12px;
      padding: 4px 8px;
      border: 1px solid #bcccdc;
      border-radius: 4px;
      background: #ffffff;
      color: #102a43;
      cursor: pointer;
    }
    .workspace {
      flex: 1;
      min-height: 0;
      width: 100%;
    }
    .pane {
      height: 100%;
      width: 100%;
      display: flex;
      flex-direction: column;
      background: #ffffff;
    }
  `;

  connectedCallback() {
    super.connectedCallback();
    if (!this.sse) {
      this.sse = new SSEController<
        HistoryMetadataResponse,
        HistoryMetadataRequest
      >(
        this,
        '',
        HISTORY_TRAFFIC_PATH,
        {},
        {
          autoConnect: this.autoConnect,
          onValue: item => {
            this.liveEntries = [...this.liveEntries, item];
          },
        },
      );
      if (this.autoConnect) {
        this.sse.connect();
      }
    }
    if (!this.annSSE) {
      this.annSSE = new SSEController<
        AnnotationsSnapshot,
        Record<string, never>
      >(
        this,
        '',
        ANNOTATIONS_EVENTS_PATH,
        {},
        {
          autoConnect: this.autoConnect,
          onValue: snap => {
            if (snap.Version < this.annotationsVersion) return;
            this.annotationsVersion = snap.Version;
            const next = new Map<number, Annotation>();
            for (const ann of snap.Annotations || []) {
              next.set(ann.RoundTripID, ann);
            }
            this.annotations = next;
            if (this.selectedId !== null) {
              this._syncAnnotationInputs(this.selectedId);
            }
          },
        },
      );
      if (this.autoConnect) {
        this.annSSE.connect();
      }
    }
  }

  private get _statusBounds(): { min: number; max: number } {
    const found = STATUS_GROUPS.find(g => g.value === this.statusFilter);
    return found ? { min: found.min, max: found.max } : { min: 0, max: 0 };
  }

  private get _displayedRows(): RowData[] {
    if (this.searchResults !== null) {
      return this.searchResults.map(m =>
        toTableRow(m, this.annotations.get(m.ID)),
      );
    }
    const host = this.hostFilter.trim().toLowerCase();
    const method = this.methodFilter.trim().toUpperCase();
    const { min, max } = this._statusBounds;

    return this.liveEntries
      .filter(m => {
        if (
          this.inScopeOnly &&
          !isInScope(this.scopeRules, m.Scheme, m.Host, m.PathAndQuery)
        ) {
          return false;
        }
        if (host && !m.Host.toLowerCase().includes(host)) return false;
        if (method && m.Method.toUpperCase() !== method) return false;
        if (min > 0 && m.StatusCode < min) return false;
        if (max > 0 && m.StatusCode > max) return false;
        return true;
      })
      .map(m => toTableRow(m, this.annotations.get(m.ID)));
  }

  private async _runSearch(e?: Event) {
    e?.preventDefault();
    const hasServerQuery = this.queryFilter.trim() !== '';
    const hasAnyFilter =
      hasServerQuery ||
      this.hostFilter.trim() !== '' ||
      this.methodFilter !== '' ||
      this.statusFilter !== '' ||
      this.inScopeOnly;

    if (!hasAnyFilter) {
      this.searchResults = null;
      this.searchHasMore = false;
      this.searchError = '';
      return;
    }

    const { min, max } = this._statusBounds;
    const req: HistorySearchRequest = {
      Host: this.hostFilter.trim(),
      Method: this.methodFilter,
      StatusMin: min,
      StatusMax: max,
      Query: this.queryFilter.trim(),
      InScopeOnly: this.inScopeOnly,
      Limit: 500,
    };

    this.searching = true;
    this.searchError = '';
    try {
      const res = await searchHistory(req);
      this.searchResults = res.Entries || [];
      this.searchHasMore = Boolean(res.HasMore);
    } catch (err) {
      this.searchError =
        err instanceof Error ? err.message : 'Failed to search history';
    } finally {
      this.searching = false;
    }
  }

  private _clearFilters() {
    this.hostFilter = '';
    this.methodFilter = '';
    this.statusFilter = '';
    this.queryFilter = '';
    this.inScopeOnly = false;
    this.searchResults = null;
    this.searchHasMore = false;
    this.searchError = '';
  }

  private _syncAnnotationInputs(id: number) {
    const ann = this.annotations.get(id);
    this.noteTagsInput = ann?.Tags ? ann.Tags.join(', ') : '';
    this.noteTextInput = ann?.Note ?? '';
    this.noteColorInput = ann?.Color ?? '';
  }

  async selectEntryById(id: number) {
    this.selectedId = id;
    this.entryError = '';
    this._syncAnnotationInputs(id);

    const cached = this.entryCache.get(id);
    if (cached) {
      this.selectedEntry = cached;
      return;
    }

    this.entryLoading = true;
    try {
      const entry = await fetchHistoryEntry({ ID: id });
      this.entryCache.set(id, entry);
      if (this.selectedId === id) {
        this.selectedEntry = entry;
      }
    } catch (err) {
      if (this.selectedId === id) {
        this.selectedEntry = null;
        this.entryError =
          err instanceof Error ? err.message : 'Failed to load entry';
      }
    } finally {
      if (this.selectedId === id) {
        this.entryLoading = false;
      }
    }
  }

  private async _onRowSelect(e: CustomEvent<RowSelectDetail>) {
    await this.selectEntryById(e.detail.id);
  }

  private async _saveAnnotation(e: Event) {
    e.preventDefault();
    if (this.selectedId === null) return;
    const tags = this.noteTagsInput
      .split(',')
      .map(t => t.trim())
      .filter(Boolean);
    if (tags.length === 0 && !this.noteTextInput.trim() && !this.noteColorInput) {
      await deleteAnnotation({ RoundTripID: this.selectedId });
      return;
    }
    await upsertAnnotation({
      RoundTripID: this.selectedId,
      Tags: tags,
      Note: this.noteTextInput.trim(),
      Color: this.noteColorInput,
      Author: 'human',
    });
  }

  private _sendToRepeater() {
    if (this.selectedId === null) return;
    this.dispatchEvent(
      new CustomEvent<{ sourceRoundTripID: number }>('send-to-repeater', {
        detail: { sourceRoundTripID: this.selectedId },
        bubbles: true,
        composed: true,
      }),
    );
  }

  render() {
    const rows = this._displayedRows;
    const sseStatus = this.sse?.status ?? 'idle';
    const isSearchMode = this.searchResults !== null;

    return html`
      <form class="filter-bar" @submit=${this._runSearch}>
        <input
          type="search"
          aria-label="Search requests and responses"
          placeholder="Search URL, headers, or body (Enter to query DB)..."
          .value=${this.queryFilter}
          @input=${(e: Event) => {
            this.queryFilter = (e.target as HTMLInputElement).value;
            if (!this.queryFilter.trim() && isSearchMode) {
              this.searchResults = null;
            }
          }}
        />
        <input
          type="text"
          aria-label="Filter by host"
          placeholder="Host"
          .value=${this.hostFilter}
          @input=${(e: Event) => {
            this.hostFilter = (e.target as HTMLInputElement).value;
          }}
        />
        <select
          aria-label="Filter by HTTP method"
          .value=${this.methodFilter}
          @change=${(e: Event) => {
            this.methodFilter = (e.target as HTMLSelectElement).value;
          }}
        >
          ${METHODS.map(
            m => html`<option value="${m}">${m || 'All methods'}</option>`,
          )}
        </select>
        <select
          aria-label="Filter by status code"
          .value=${this.statusFilter}
          @change=${(e: Event) => {
            this.statusFilter = (e.target as HTMLSelectElement).value;
          }}
        >
          ${STATUS_GROUPS.map(
            g => html`<option value="${g.value}">${g.label}</option>`,
          )}
        </select>
        <label class="check">
          <input
            type="checkbox"
            .checked=${this.inScopeOnly}
            @change=${(e: Event) => {
              this.inScopeOnly = (e.target as HTMLInputElement).checked;
              if (this.searchResults !== null) {
                void this._runSearch();
              }
            }}
          />
          In-scope only
        </label>
        <button type="submit" class="primary" ?disabled=${this.searching}>
          ${this.searching ? 'Searching...' : 'Search'}
        </button>
        <button type="button" @click=${this._clearFilters}>Clear</button>
        <button
          type="button"
          ?disabled=${this.selectedId === null}
          @click=${this._sendToRepeater}
        >
          Send to Repeater
        </button>

        <div class="status-pill">
          <span class="dot ${sseStatus}"></span>
          <span>
            ${isSearchMode
              ? `Search: ${rows.length}${this.searchHasMore ? '+' : ''} matches`
              : `Live: ${rows.length} / ${this.liveEntries.length}`}
          </span>
        </div>
      </form>

      ${this.searchError
        ? html`<div class="error-banner">${this.searchError}</div>`
        : ''}
      ${this.entryError
        ? html`<div class="error-banner">${this.entryError}</div>`
        : ''}
      ${this.selectedId !== null
        ? html`
            <form class="annotate-bar" @submit=${this._saveAnnotation}>
              <strong>#${this.selectedId}</strong>
              <input
                type="text"
                aria-label="Entry tags"
                placeholder="Tags (comma-separated)"
                .value=${this.noteTagsInput}
                @input=${(e: Event) => {
                  this.noteTagsInput = (e.target as HTMLInputElement).value;
                }}
              />
              <input
                class="note"
                type="text"
                aria-label="Entry note"
                placeholder="Note..."
                .value=${this.noteTextInput}
                @input=${(e: Event) => {
                  this.noteTextInput = (e.target as HTMLInputElement).value;
                }}
              />
              <select
                aria-label="Entry highlight color"
                .value=${this.noteColorInput}
                @change=${(e: Event) => {
                  this.noteColorInput = (e.target as HTMLSelectElement).value;
                }}
              >
                <option value="">No highlight</option>
                <option value="yellow">Yellow</option>
                <option value="red">Red</option>
                <option value="green">Green</option>
                <option value="blue">Blue</option>
              </select>
              <button type="submit">Save Note</button>
            </form>
          `
        : ''}

      <div class="workspace">
        <wtk-divider direction="horizontal">
          <div slot="primary" class="pane">
            <wtk-table
              .headers=${TABLE_HEADERS}
              .rows=${rows}
              .selectedId=${this.selectedId}
              @row-select=${this._onRowSelect}
            ></wtk-table>
          </div>
          <div slot="secondary" class="pane">
            <wtk-divider direction="vertical">
              <div slot="primary" class="pane">
                <wtk-http-viewer
                  title="Request"
                  mode="request"
                  .scheme=${this.selectedEntry?.Metadata.Scheme ?? 'https'}
                  .original=${this.selectedEntry?.OriginalRequest ?? ''}
                  .edited=${this.selectedEntry?.EditedRequest ?? ''}
                  .isEdited=${Boolean(
                    this.selectedEntry?.Metadata.RequestEdited,
                  )}
                  .loading=${this.entryLoading}
                ></wtk-http-viewer>
              </div>
              <div slot="secondary" class="pane">
                <wtk-http-viewer
                  title="Response"
                  mode="response"
                  .original=${this.selectedEntry?.OriginalResponse ?? ''}
                  .edited=${this.selectedEntry?.EditedResponse ?? ''}
                  .isEdited=${Boolean(
                    this.selectedEntry?.Metadata.ResponseEdited,
                  )}
                  .loading=${this.entryLoading}
                ></wtk-http-viewer>
              </div>
            </wtk-divider>
          </div>
        </wtk-divider>
      </div>
    `;
  }
}
