import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';
import { ref } from 'lit/directives/ref.js';

import './wtk-divider.js';
import './wtk-table.js';
import './wtk-http-viewer.js';
import { buildCurlCommand } from './wtk-http-viewer.js';

import type {
  Header,
  RowContextMenuDetail,
  RowData,
  RowSelectDetail,
} from './wtk-table.js';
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
import { ScopeRule, addScopeRule, isInScope } from './model/scope-api.js';
import {
  ANNOTATIONS_EVENTS_PATH,
  Annotation,
  AnnotationsSnapshot,
  deleteAnnotation,
  upsertAnnotation,
} from './model/collab-api.js';
import { HistoryDiffResponse, diffHistoryEntries } from './model/mvp6-api.js';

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

const STATIC_EXT_RE =
  /\.(?:css(?:\.map)?|png|jpe?g|gif|webp|svg|ico|cur|bmp|tiff?|avif|heic|heif|mp3|wav|ogg|oga|opus|m4a|aac|flac|weba|midi?|mp4|m4v|webm|ogv|mov|avi|mkv|wmv|flv|woff2?|ttf|otf|eot)(?:$|\?)/i;

const LEGACY_FONT_MIMES = new Set([
  'application/font-woff',
  'application/font-woff2',
  'application/x-font-woff',
  'application/x-font-ttf',
  'application/x-font-otf',
  'application/vnd.ms-fontobject',
]);

function isStaticAsset(m: HistoryMetadataResponse): boolean {
  const method = (m.Method || '').toUpperCase();
  if (method !== 'GET' && method !== 'HEAD') {
    return false;
  }
  if (m.RequestEdited || m.ResponseEdited) {
    return false;
  }
  const st = m.StatusCode || 0;
  if (
    st >= 500 ||
    st === 401 ||
    st === 403 ||
    (st >= 300 && st < 400 && st !== 304)
  ) {
    return false;
  }
  const ct = (m.ContentType || '').split(';')[0].trim().toLowerCase();
  if (
    ct.startsWith('image/') ||
    ct.startsWith('audio/') ||
    ct.startsWith('video/') ||
    ct.startsWith('font/') ||
    ct === 'text/css' ||
    LEGACY_FONT_MIMES.has(ct)
  ) {
    return true;
  }
  if (ct === '' || ct === 'application/octet-stream') {
    return STATIC_EXT_RE.test(m.PathAndQuery || '');
  }
  return false;
}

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

  @property({ type: String }) proxyAddr = '127.0.0.1:8989';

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

  @state() private hideStatic = true;

  @state() private agentOnly = false;

  @state() private annotatedOnly = false;

  @state() private selectedId: number | null = null;

  @state() private selectedEntry: HistoryEntryResponse | null = null;

  @state() private entryLoading = false;

  @state() private entryError = '';

  @state() private contextMenu: {
    id: number;
    meta: HistoryMetadataResponse;
    x: number;
    y: number;
  } | null = null;

  @state() private compareBaseId: number | null = null;

  @state() private diffResult: HistoryDiffResponse | null = null;

  @state() private diffError = '';

  @state() private annotationsVersion = 0;

  @state() private annotations = new Map<number, Annotation>();

  @state() private noteTagsInput = '';

  @state() private noteTextInput = '';

  @state() private noteColorInput = '';

  @state() private toastMsg = '';

  private _toastTimer?: number;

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
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .filter-bar {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
      background: var(--wapty-surface, #ffffff);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      flex-wrap: wrap;
    }
    .filter-bar input,
    .filter-bar select {
      font-family: inherit;
      font-size: 13px;
      padding: 5px 9px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .filter-bar input[type='search'] {
      min-width: 220px;
      flex: 1 1 220px;
    }
    .filter-bar button {
      font-family: inherit;
      font-size: 12.5px;
      font-weight: 500;
      padding: 5px 10px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface-alt, #f8fafc);
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
      transition: background 0.15s;
    }
    .filter-bar button.primary {
      background: var(--wapty-accent, #1d4ed8);
      color: #ffffff;
      border-color: var(--wapty-accent, #1d4ed8);
      font-weight: 600;
    }
    .filter-bar button:hover:not(:disabled) {
      background: var(--wapty-surface-hover, #f1f5f9);
    }
    .filter-bar button.primary:hover:not(:disabled) {
      background: var(--wapty-accent-hover, #1e40af);
    }
    .filter-bar button:disabled {
      opacity: 0.45;
      cursor: default;
    }
    .filter-bar label.check {
      display: inline-flex;
      align-items: center;
      gap: 5px;
      font-size: 12.5px;
      color: var(--wapty-text-secondary, #334155);
      user-select: none;
      cursor: pointer;
    }
    .status-pill {
      margin-left: auto;
      font-size: 12px;
      font-weight: 500;
      color: var(--wapty-text-muted, #475569);
      background: var(--wapty-surface-alt, #f8fafc);
      border: 1px solid var(--wapty-border, #e2e8f0);
      padding: 3px 10px;
      border-radius: 999px;
      display: flex;
      align-items: center;
      gap: 6px;
      font-variant-numeric: tabular-nums;
    }
    .dot {
      width: 8px;
      height: 8px;
      border-radius: 50%;
      background: #94a3b8;
      display: inline-block;
    }
    .dot.open {
      background: #16a34a;
    }
    .dot.error {
      background: #dc2626;
    }
    .toast-pill {
      font-size: 12px;
      font-weight: 600;
      padding: 3px 10px;
      border-radius: 999px;
      background: var(--wapty-pill-green-bg, #dcfce7);
      color: var(--wapty-pill-green-text, #166534);
    }
    .error-banner {
      padding: 6px 12px;
      background: var(--wapty-danger-bg, #fef2f2);
      color: var(--wapty-danger, #b91c1c);
      font-size: 12px;
      border-bottom: 1px solid var(--wapty-danger-border, #fca5a5);
    }
    .annotate-bar {
      display: flex;
      align-items: center;
      gap: 6px;
      padding: 6px 12px;
      background: var(--wapty-surface-alt, #f8fafc);
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      font-size: 12px;
      flex-wrap: wrap;
    }
    .annotate-id {
      font-weight: 700;
      padding: 2px 7px;
      border-radius: 4px;
      background: var(--wapty-accent-soft, #dbeafe);
      color: var(--wapty-accent-text, #1e3a8a);
      font-variant-numeric: tabular-nums;
    }
    .annotate-bar input,
    .annotate-bar select {
      font-family: inherit;
      font-size: 12px;
      padding: 4px 8px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    .annotate-bar input.note {
      flex: 1 1 200px;
    }
    .annotate-bar button {
      font-family: inherit;
      font-size: 12px;
      font-weight: 500;
      padding: 4px 10px;
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
    }
    .annotate-bar button:hover {
      background: var(--wapty-surface-hover, #f1f5f9);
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
      background: var(--wapty-surface, #ffffff);
      min-height: 0;
    }
    .context-menu {
      position: fixed;
      z-index: 1000;
      min-width: 190px;
      background: var(--wapty-surface, #ffffff);
      border: 1px solid var(--wapty-border-strong, #cbd5e1);
      border-radius: 6px;
      box-shadow: 0 8px 24px rgba(15, 23, 42, 0.16);
      padding: 4px;
      display: flex;
      flex-direction: column;
      gap: 2px;
    }
    .context-menu button {
      text-align: left;
      font-family: inherit;
      font-size: 12.5px;
      padding: 6px 10px;
      border: none;
      border-radius: 4px;
      background: transparent;
      color: var(--wapty-text, #0f172a);
      cursor: pointer;
    }
    .context-menu button:hover {
      background: var(--wapty-row-hover, #eff6ff);
    }
    .context-sep {
      height: 1px;
      background: var(--wapty-border, #e2e8f0);
      margin: 3px 4px;
    }
    .diff-panel {
      max-height: 280px;
      overflow: auto;
      background: var(--wapty-surface-alt, #f8fafc);
      border-bottom: 2px solid var(--wapty-accent, #1d4ed8);
      padding: 10px 14px;
      font-size: 12px;
    }
    .diff-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 10px;
      margin-bottom: 8px;
      font-weight: 600;
    }
    .diff-pre {
      margin: 4px 0 0 0;
      padding: 8px 10px;
      border-radius: 5px;
      background: var(--wapty-surface, #ffffff);
      border: 1px solid var(--wapty-border, #e2e8f0);
      font-family: var(--wapty-font-mono, monospace);
      font-size: 12px;
      white-space: pre-wrap;
      word-break: break-word;
    }
    .diff-line {
      display: block;
    }
    .diff-added {
      background: var(--wapty-hl-green, #dcfce7);
      color: var(--wapty-pill-green-text, #166534);
    }
    .diff-removed {
      background: var(--wapty-hl-red, #fee2e2);
      color: var(--wapty-pill-red-text, #991b1b);
    }
    .diff-changed {
      background: var(--wapty-hl-yellow, #fef9c3);
      color: var(--wapty-pill-amber-text, #92400e);
    }
    .diff-section-title {
      margin-top: 6px;
    }
  `;

  private _closeContextMenu = () => {
    this.contextMenu = null;
  };

  private _onKeyDown = (e: KeyboardEvent) => {
    if (e.key === 'Escape') {
      if (this.contextMenu) {
        this.contextMenu = null;
        return;
      }
      if (this.diffResult) {
        this.diffResult = null;
        this.compareBaseId = null;
      }
      return;
    }
    if (
      e.key === '/' &&
      !e.ctrlKey &&
      !e.metaKey &&
      !e.altKey &&
      this.offsetParent !== null
    ) {
      const target = e.composedPath()[0];
      if (
        target instanceof HTMLElement &&
        (target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.tagName === 'SELECT' ||
          target.isContentEditable)
      ) {
        return;
      }
      const searchInput = this.shadowRoot?.querySelector(
        'input[type="search"]',
      ) as HTMLInputElement | null;
      if (searchInput) {
        e.preventDefault();
        searchInput.focus();
        searchInput.select();
      }
    }
  };

  private _showToast(msg: string) {
    this.toastMsg = msg;
    if (this._toastTimer !== undefined) {
      window.clearTimeout(this._toastTimer);
    }
    this._toastTimer = window.setTimeout(() => {
      this.toastMsg = '';
      this._toastTimer = undefined;
    }, 2200);
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    window.removeEventListener('click', this._closeContextMenu);
    window.removeEventListener('keydown', this._onKeyDown);
    if (this._toastTimer !== undefined) {
      window.clearTimeout(this._toastTimer);
      this._toastTimer = undefined;
    }
  }

  connectedCallback() {
    super.connectedCallback();
    window.addEventListener('click', this._closeContextMenu);
    window.addEventListener('keydown', this._onKeyDown);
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
    const base = this.searchResults !== null ? this.searchResults : this.liveEntries;
    const host = this.hostFilter.trim().toLowerCase();
    const method = this.methodFilter.trim().toUpperCase();
    const { min, max } = this._statusBounds;

    return base
      .filter(m => {
        if (this.hideStatic && isStaticAsset(m)) return false;
        if (this.agentOnly && !m.ProxyName.startsWith('agent:')) return false;
        if (this.annotatedOnly && !this.annotations.has(m.ID)) return false;
        if (this.searchResults !== null) return true;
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
    this.hideStatic = true;
    this.agentOnly = false;
    this.annotatedOnly = false;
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

  private _onRowContextMenu(e: CustomEvent<RowContextMenuDetail>) {
    const meta = e.detail.row._meta as HistoryMetadataResponse | undefined;
    if (!meta) return;
    this.contextMenu = {
      id: e.detail.id,
      meta,
      x: e.detail.clientX,
      y: e.detail.clientY,
    };
  }

  private async _compareWith(targetId: number) {
    if (this.compareBaseId === null || this.compareBaseId === targetId) {
      this.compareBaseId = targetId;
      this.diffResult = null;
      this.diffError = '';
      return;
    }
    this.diffError = '';
    try {
      this.diffResult = await diffHistoryEntries({
        ID1: this.compareBaseId,
        ID2: targetId,
      });
    } catch (err) {
      this.diffError =
        err instanceof Error ? err.message : 'Failed to diff entries';
    }
  }

  private async _quickScope(host: string, exclude: boolean) {
    try {
      await addScopeRule({
        Exclude: exclude,
        Scheme: '',
        HostPattern: host,
        PathPrefix: '',
      });
      this.dispatchEvent(
        new CustomEvent('scope-refresh', { bubbles: true, composed: true }),
      );
      this._showToast(exclude ? `Excluded ${host}` : `Included ${host}`);
    } catch (err) {
      this.entryError =
        err instanceof Error ? err.message : 'Failed to update scope';
    }
  }

  private async _quickHighlight(id: number, color: string) {
    try {
      const existing = this.annotations.get(id);
      if (!color && !existing?.Note && !(existing?.Tags?.length)) {
        await deleteAnnotation({ RoundTripID: id });
        this._showToast(`Cleared highlight on #${id}`);
        return;
      }
      await upsertAnnotation({
        RoundTripID: id,
        Tags: existing?.Tags ?? [],
        Note: existing?.Note ?? '',
        Color: color,
        Author: 'human',
      });
      this._showToast(
        color ? `Highlighted #${id} ${color}` : `Cleared highlight on #${id}`,
      );
    } catch (err) {
      this.entryError =
        err instanceof Error ? err.message : 'Failed to update highlight';
    }
  }

  private async _copyEntryCurl(id: number) {
    try {
      const entry =
        this.entryCache.get(id) ?? (await fetchHistoryEntry({ ID: id }));
      const raw =
        entry.Metadata.RequestEdited && entry.EditedRequest
          ? entry.EditedRequest
          : entry.OriginalRequest;
      await navigator.clipboard.writeText(
        buildCurlCommand(raw, entry.Metadata.Scheme),
      );
      this._showToast(`Copied #${id} as curl`);
    } catch {
      // ignore clipboard errors
    }
  }

  private async _saveAnnotation(e: Event) {
    e.preventDefault();
    if (this.selectedId === null) return;
    const tags = this.noteTagsInput
      .split(',')
      .map(t => t.trim())
      .filter(Boolean);
    try {
      if (tags.length === 0 && !this.noteTextInput.trim() && !this.noteColorInput) {
        await deleteAnnotation({ RoundTripID: this.selectedId });
        this._showToast(`Cleared note on #${this.selectedId}`);
        return;
      }
      await upsertAnnotation({
        RoundTripID: this.selectedId,
        Tags: tags,
        Note: this.noteTextInput.trim(),
        Color: this.noteColorInput,
        Author: 'human',
      });
      this._showToast(`Saved note on #${this.selectedId}`);
    } catch (err) {
      this.entryError =
        err instanceof Error ? err.message : 'Failed to save annotation';
    }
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

  private _sendToFuzzer() {
    if (!this.selectedEntry) return;
    const m = this.selectedEntry.Metadata;
    const raw =
      m.RequestEdited && this.selectedEntry.EditedRequest
        ? this.selectedEntry.EditedRequest
        : this.selectedEntry.OriginalRequest;
    let host = m.Host;
    let port = 0;
    const colon = host.lastIndexOf(':');
    if (colon > 0 && !host.endsWith(']')) {
      const parsedPort = parseInt(host.slice(colon + 1), 10);
      if (!Number.isNaN(parsedPort)) {
        host = host.slice(0, colon);
        port = parsedPort;
      }
    }
    this.dispatchEvent(
      new CustomEvent<{
        scheme: string;
        host: string;
        port: number;
        rawRequest: string;
      }>('send-to-fuzzer', {
        detail: {
          scheme: m.Scheme || 'https',
          host,
          port,
          rawRequest: raw,
        },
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
        <label
          class="check"
          title="Hide images, CSS, audio, video, and fonts (JavaScript and API traffic stay visible)"
        >
          <input
            type="checkbox"
            .checked=${this.hideStatic}
            @change=${(e: Event) => {
              this.hideStatic = (e.target as HTMLInputElement).checked;
            }}
          />
          Hide static
        </label>
        <label class="check">
          <input
            type="checkbox"
            .checked=${this.agentOnly}
            @change=${(e: Event) => {
              this.agentOnly = (e.target as HTMLInputElement).checked;
            }}
          />
          Agent only
        </label>
        <label class="check">
          <input
            type="checkbox"
            .checked=${this.annotatedOnly}
            @change=${(e: Event) => {
              this.annotatedOnly = (e.target as HTMLInputElement).checked;
            }}
          />
          Annotated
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
        <button
          type="button"
          ?disabled=${!this.selectedEntry}
          @click=${this._sendToFuzzer}
        >
          Send to Fuzzer
        </button>
        <button
          type="button"
          ?disabled=${this.selectedId === null}
          @click=${() => {
            if (this.selectedId !== null) void this._compareWith(this.selectedId);
          }}
        >
          ${this.compareBaseId !== null && this.selectedId !== this.compareBaseId
            ? `Compare #${this.compareBaseId} vs #${this.selectedId ?? '?'}`
            : this.compareBaseId !== null
              ? `Compare Base: #${this.compareBaseId}`
              : 'Compare'}
        </button>

        ${this.toastMsg
          ? html`<span class="toast-pill" role="status">${this.toastMsg}</span>`
          : ''}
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
      ${this.diffError
        ? html`<div class="error-banner">${this.diffError}</div>`
        : ''}
      ${this.diffResult
        ? html`
            <div class="diff-panel">
              <div class="diff-header">
                <span>
                  Compare #${this.diffResult.ID1} (${this.diffResult.MethodA}
                  ${this.diffResult.StatusA} · ${this.diffResult.BodyBytesA} B)
                  vs #${this.diffResult.ID2} (${this.diffResult.MethodB}
                  ${this.diffResult.StatusB} · ${this.diffResult.BodyBytesB} B)
                </span>
                <button
                  type="button"
                  @click=${() => {
                    this.diffResult = null;
                    this.compareBaseId = null;
                  }}
                >
                  Close Diff
                </button>
              </div>
              ${(this.diffResult.ResponseHeaderDiffs || []).length > 0
                ? html`
                    <div><strong>Response Header Diffs</strong></div>
                    <pre class="diff-pre">
${this.diffResult.ResponseHeaderDiffs.map(
                        h =>
                          html`<span class="diff-line diff-${h.Kind}"
                            >${h.Kind === 'added'
                              ? `+ ${h.Name}: ${h.ValueB}`
                              : h.Kind === 'removed'
                                ? `- ${h.Name}: ${h.ValueA}`
                                : `~ ${h.Name}: ${h.ValueA} -> ${h.ValueB}`}</span
                          >`,
                      )}</pre
                    >
                  `
                : ''}
              ${(this.diffResult.ResponseBodyDiff || []).length > 0
                ? html`
                    <div class="diff-section-title">
                      <strong>Response Body Diff</strong>
                    </div>
                    <pre class="diff-pre">
${this.diffResult.ResponseBodyDiff.map(
                        d =>
                          html`<span class="diff-line diff-${d.Kind}"
                            >${d.Kind === 'added'
                              ? '+ '
                              : d.Kind === 'removed'
                                ? '- '
                                : '  '}${d.Text}</span
                          >`,
                      )}</pre
                    >
                  `
                : html`<div>Response bodies are identical.</div>`}
            </div>
          `
        : ''}
      ${this.selectedId !== null
        ? html`
            <form class="annotate-bar" @submit=${this._saveAnnotation}>
              <span class="annotate-id">#${this.selectedId}</span>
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
              .emptyMessage=${isSearchMode
                ? 'No matching requests found.'
                : `No traffic captured yet. Configure your browser proxy to ${this.proxyAddr} (and trust /ca.crt), or send a request from Repeater.`}
              @row-select=${this._onRowSelect}
              @row-contextmenu=${this._onRowContextMenu}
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
      ${this.contextMenu
        ? html`
            <div
              class="context-menu"
              ${ref(el => {
                if (el instanceof HTMLElement && this.contextMenu) {
                  const rect = el.getBoundingClientRect();
                  const w = rect.width || 210;
                  const h = rect.height || 300;
                  const left = Math.max(
                    8,
                    Math.min(this.contextMenu.x, window.innerWidth - w - 8),
                  );
                  const top = Math.max(
                    8,
                    Math.min(this.contextMenu.y, window.innerHeight - h - 8),
                  );
                  el.style.left = `${left}px`;
                  el.style.top = `${top}px`;
                }
              })}
              @click=${(e: Event) => e.stopPropagation()}
            >
              <button
                type="button"
                @click=${() => {
                  this.selectedId = this.contextMenu!.id;
                  this._sendToRepeater();
                  this.contextMenu = null;
                }}
              >
                Send #${this.contextMenu.id} to Repeater
              </button>
              <button
                type="button"
                @click=${async () => {
                  const id = this.contextMenu!.id;
                  this.contextMenu = null;
                  await this.selectEntryById(id);
                  this._sendToFuzzer();
                }}
              >
                Send #${this.contextMenu.id} to Fuzzer
              </button>
              <button
                type="button"
                @click=${() => {
                  const id = this.contextMenu!.id;
                  this.contextMenu = null;
                  void this._compareWith(id);
                }}
              >
                ${this.compareBaseId !== null &&
                this.compareBaseId !== this.contextMenu.id
                  ? `Compare with #${this.compareBaseId}`
                  : 'Select as Compare Base'}
              </button>
              <div class="context-sep"></div>
              <button
                type="button"
                @click=${() => {
                  const h = this.contextMenu!.meta.Host;
                  this.contextMenu = null;
                  void this._quickScope(h, false);
                }}
              >
                + Include Host in Scope
              </button>
              <button
                type="button"
                @click=${() => {
                  const h = this.contextMenu!.meta.Host;
                  this.contextMenu = null;
                  void this._quickScope(h, true);
                }}
              >
                − Exclude Host from Scope
              </button>
              <div class="context-sep"></div>
              <button
                type="button"
                @click=${() => {
                  const m = this.contextMenu!.meta;
                  const u = `${m.Scheme}://${m.Host}${m.PathAndQuery}`;
                  this.contextMenu = null;
                  void navigator.clipboard
                    .writeText(u)
                    .then(() => this._showToast('Copied URL'))
                    .catch(() => {});
                }}
              >
                Copy URL
              </button>
              <button
                type="button"
                @click=${() => {
                  const id = this.contextMenu!.id;
                  this.contextMenu = null;
                  void this._copyEntryCurl(id);
                }}
              >
                Copy as curl
              </button>
              <div class="context-sep"></div>
              <button
                type="button"
                @click=${() => {
                  const id = this.contextMenu!.id;
                  this.contextMenu = null;
                  void this._quickHighlight(id, 'yellow');
                }}
              >
                Highlight Yellow
              </button>
              <button
                type="button"
                @click=${() => {
                  const id = this.contextMenu!.id;
                  this.contextMenu = null;
                  void this._quickHighlight(id, 'red');
                }}
              >
                Highlight Red
              </button>
              <button
                type="button"
                @click=${() => {
                  const id = this.contextMenu!.id;
                  this.contextMenu = null;
                  void this._quickHighlight(id, '');
                }}
              >
                Clear Highlight
              </button>
            </div>
          `
        : ''}
    `;
  }
}
