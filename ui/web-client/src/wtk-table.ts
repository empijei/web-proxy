import { LitElement, html, css } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';
import { repeat } from 'lit/directives/repeat.js';
import { ref } from 'lit/directives/ref.js';

export interface RowData {
  ID: number;
  [key: string]: unknown;
}

export interface Header {
  Key: string;
  Label: string;
  Width?: number;
}

export interface RowSelectDetail {
  id: number;
  row: RowData;
}

export interface RowContextMenuDetail {
  id: number;
  row: RowData;
  clientX: number;
  clientY: number;
}

const DEFAULT_COL_WIDTH = 150;
const MIN_COL_WIDTH = 50;
const VIRTUAL_THRESHOLD = 150;
const VIRTUAL_ROW_HEIGHT = 33;
const VIRTUAL_OVERSCAN = 15;

@customElement('wtk-table')
export class WTKTable extends LitElement {
  @property({ type: Array }) rows: RowData[] = [];

  @property({ type: Array }) headers: Header[] = [];

  @property({ type: Number }) selectedId: number | null = null;

  @property({ type: Boolean }) sortable = true;

  @property({ type: String }) emptyMessage = '';

  @state() private columnWidths: number[] = [];

  @state() private sortKey: string | null = null;

  @state() private sortDir: 'asc' | 'desc' = 'asc';

  @state() private scrollOffset = 0;

  @state() private viewportHeight = 0;

  private startX = 0;

  private startWidth = 0;

  private resizingColIndex = -1;

  private resizeObserver?: ResizeObserver;

  static styles = css`
    :host {
      display: block;
      height: 100%;
      overflow: auto;
      font-family: inherit;
      font-size: 13px;
      outline: none;
      background: var(--wapty-surface, #ffffff);
      color: var(--wapty-text, #0f172a);
    }
    table {
      border-collapse: collapse;
      width: 100%;
      table-layout: fixed;
    }
    thead {
      position: sticky;
      top: 0;
      z-index: 2;
    }
    th,
    td {
      border-bottom: 1px solid var(--wapty-border, #e2e8f0);
      border-right: 1px solid var(--wapty-border, #e2e8f0);
      padding: 6px 10px;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      text-align: left;
      box-sizing: border-box;
    }
    th:last-child,
    td:last-child {
      border-right: none;
    }
    th {
      position: relative;
      background-color: var(--wapty-surface-alt, #f8fafc);
      border-bottom: 1px solid var(--wapty-border-strong, #cbd5e1);
      user-select: none;
      font-size: 11.5px;
      font-weight: 600;
      text-transform: uppercase;
      letter-spacing: 0.03em;
      color: var(--wapty-text-muted, #475569);
    }
    th.sortable {
      cursor: pointer;
    }
    th.sortable:hover {
      background-color: var(--wapty-surface-hover, #f1f5f9);
      color: var(--wapty-text, #0f172a);
    }
    .sort-indicator {
      margin-left: 4px;
      font-size: 9px;
      color: var(--wapty-accent, #1d4ed8);
    }
    tbody tr {
      cursor: pointer;
      height: 33px;
      transition: background-color 0.08s;
    }
    tbody tr:nth-child(even) {
      background-color: var(--wapty-row-alt, #f8fafc);
    }
    tbody tr:hover {
      background-color: var(--wapty-row-hover, #eff6ff);
    }
    tbody tr.highlight-yellow {
      background-color: var(--wapty-hl-yellow, #fef9c3);
    }
    tbody tr.highlight-red {
      background-color: var(--wapty-hl-red, #fee2e2);
    }
    tbody tr.highlight-green {
      background-color: var(--wapty-hl-green, #dcfce7);
    }
    tbody tr.highlight-blue {
      background-color: var(--wapty-hl-blue, #dbeafe);
    }
    tbody tr.selected {
      background-color: var(--wapty-row-selected, #dbeafe);
      color: var(--wapty-row-selected-text, #1e3a8a);
      font-weight: 500;
    }
    td.num {
      font-variant-numeric: tabular-nums;
    }
    .cell-pill {
      display: inline-block;
      font-size: 11px;
      font-weight: 700;
      padding: 1px 6px;
      border-radius: 4px;
      line-height: 1.4;
      font-variant-numeric: tabular-nums;
    }
    .m-get {
      background: var(--wapty-pill-blue-bg, #dbeafe);
      color: var(--wapty-pill-blue-text, #1e40af);
    }
    .m-post {
      background: var(--wapty-pill-green-bg, #dcfce7);
      color: var(--wapty-pill-green-text, #166534);
    }
    .m-put,
    .m-patch {
      background: var(--wapty-pill-amber-bg, #fef3c7);
      color: var(--wapty-pill-amber-text, #92400e);
    }
    .m-delete {
      background: var(--wapty-pill-red-bg, #fee2e2);
      color: var(--wapty-pill-red-text, #991b1b);
    }
    .m-other {
      background: var(--wapty-pill-gray-bg, #e2e8f0);
      color: var(--wapty-pill-gray-text, #334155);
    }
    .s-2xx {
      background: var(--wapty-pill-green-bg, #dcfce7);
      color: var(--wapty-pill-green-text, #166534);
    }
    .s-3xx {
      background: var(--wapty-pill-blue-bg, #dbeafe);
      color: var(--wapty-pill-blue-text, #1e40af);
    }
    .s-4xx {
      background: var(--wapty-pill-amber-bg, #fef3c7);
      color: var(--wapty-pill-amber-text, #92400e);
    }
    .s-5xx {
      background: var(--wapty-pill-red-bg, #fee2e2);
      color: var(--wapty-pill-red-text, #991b1b);
    }
    .p-agent {
      background: var(--wapty-pill-purple-bg, #ede9fe);
      color: var(--wapty-pill-purple-text, #5b21b6);
    }
    .p-edited {
      background: var(--wapty-pill-amber-bg, #fef3c7);
      color: var(--wapty-pill-amber-text, #92400e);
    }
    .p-interesting {
      background: var(--wapty-pill-amber-bg, #fef3c7);
      color: var(--wapty-pill-amber-text, #92400e);
    }
    .empty-state {
      padding: 40px 24px;
      text-align: center;
      color: var(--wapty-text-muted, #475569);
      font-size: 13px;
      line-height: 1.6;
    }
    tr.spacer,
    tr.spacer:hover {
      background: transparent;
      cursor: default;
      height: auto;
    }
    tr.spacer td {
      border: none;
      padding: 0;
    }
    .resizer {
      position: absolute;
      top: 0;
      right: 0;
      width: 6px;
      height: 100%;
      cursor: col-resize;
      user-select: none;
      z-index: 1;
    }
    .resizer:hover,
    .resizer.active {
      background-color: var(--wapty-accent, #1d4ed8);
    }
  `;

  connectedCallback() {
    super.connectedCallback();
    if (!this.hasAttribute('tabindex')) {
      this.setAttribute('tabindex', '0');
    }
    this.addEventListener('scroll', this._onScroll, { passive: true });
    this.addEventListener('keydown', this._onKeyDown);
    if (typeof ResizeObserver !== 'undefined') {
      this.resizeObserver = new ResizeObserver(entries => {
        for (const entry of entries) {
          this.viewportHeight = entry.contentRect.height;
        }
      });
      this.resizeObserver.observe(this);
    }
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    this.removeEventListener('scroll', this._onScroll);
    this.removeEventListener('keydown', this._onKeyDown);
    this.resizeObserver?.disconnect();
  }

  willUpdate(changedProperties: Map<string, unknown>) {
    if (changedProperties.has('headers')) {
      this.columnWidths = this.headers.map(
        (h, i) => this.columnWidths[i] || h.Width || DEFAULT_COL_WIDTH,
      );
    }
  }

  private get _sortedRows(): RowData[] {
    if (!this.sortKey) {
      return this.rows;
    }
    const key = this.sortKey;
    const dir = this.sortDir === 'asc' ? 1 : -1;
    return [...this.rows].sort((a, b) => {
      const av = a[key];
      const bv = b[key];
      if (av === bv) return 0;
      if (av == null) return -1 * dir;
      if (bv == null) return 1 * dir;
      if (typeof av === 'number' && typeof bv === 'number') {
        return (av - bv) * dir;
      }
      return String(av).localeCompare(String(bv)) * dir;
    });
  }

  private _onScroll = () => {
    this.scrollOffset = this.scrollTop;
  };

  private _onHeaderClick(key: string) {
    if (!this.sortable) return;
    if (this.sortKey === key) {
      this.sortDir = this.sortDir === 'asc' ? 'desc' : 'asc';
    } else {
      this.sortKey = key;
      this.sortDir = 'asc';
    }
  }

  private _onRowContextMenu(e: MouseEvent, row: RowData) {
    e.preventDefault();
    this._selectRow(row);
    this.dispatchEvent(
      new CustomEvent<RowContextMenuDetail>('row-contextmenu', {
        detail: { id: row.ID, row, clientX: e.clientX, clientY: e.clientY },
        bubbles: true,
        composed: true,
      }),
    );
  }

  private _selectRow(row: RowData) {
    this.selectedId = row.ID;
    this.dispatchEvent(
      new CustomEvent<RowSelectDetail>('row-select', {
        detail: { id: row.ID, row },
        bubbles: true,
        composed: true,
      }),
    );
  }

  private _onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') {
      return;
    }
    const rows = this._sortedRows;
    if (rows.length === 0) return;

    e.preventDefault();
    const idx = rows.findIndex(r => r.ID === this.selectedId);
    let nextIdx: number;
    if (idx === -1) {
      nextIdx = e.key === 'ArrowDown' ? 0 : rows.length - 1;
    } else if (e.key === 'ArrowDown') {
      nextIdx = Math.min(rows.length - 1, idx + 1);
    } else {
      nextIdx = Math.max(0, idx - 1);
    }
    this._selectRow(rows[nextIdx]);
  };

  private _getEventX(e: MouseEvent): number {
    if (e.clientX !== 0) {
      return e.clientX;
    }
    return e.pageX;
  }

  private _onMouseDown(e: MouseEvent, index: number) {
    e.stopPropagation();
    this.resizingColIndex = index;
    this.startX = this._getEventX(e);
    this.startWidth = this.columnWidths[index];

    document.addEventListener('mousemove', this._onMouseMove);
    document.addEventListener('mouseup', this._onMouseUp);
  }

  private _onMouseMove = (e: MouseEvent) => {
    if (this.resizingColIndex === -1) return;

    const delta = this._getEventX(e) - this.startX;
    const newWidth = Math.max(MIN_COL_WIDTH, this.startWidth + delta);

    this.columnWidths[this.resizingColIndex] = newWidth;
    this.requestUpdate();
  };

  private _onMouseUp = () => {
    this.resizingColIndex = -1;
    document.removeEventListener('mousemove', this._onMouseMove);
    document.removeEventListener('mouseup', this._onMouseUp);
  };

  private _renderCell(key: string, val: unknown) {
    if (val === undefined || val === null || val === '') {
      return '';
    }
    const str = String(val);
    if (key === 'Method') {
      const upper = str.toUpperCase();
      const cls =
        upper === 'GET'
          ? 'm-get'
          : upper === 'POST'
            ? 'm-post'
            : upper === 'PUT' || upper === 'PATCH'
              ? 'm-put'
              : upper === 'DELETE'
                ? 'm-delete'
                : 'm-other';
      return html`<span class="cell-pill ${cls}">${str}</span>`;
    }
    if (key === 'StatusCode') {
      const code = Number(val);
      if (!Number.isNaN(code) && code > 0) {
        const cls =
          code >= 500
            ? 's-5xx'
            : code >= 400
              ? 's-4xx'
              : code >= 300
                ? 's-3xx'
                : 's-2xx';
        return html`<span class="cell-pill ${cls}">${str}</span>`;
      }
      return html`<span class="cell-pill s-5xx">${str}</span>`;
    }
    if (key === 'ProxyName' && str.startsWith('agent:')) {
      return html`<span class="cell-pill p-agent">${str}</span>`;
    }
    if (key === 'Edited') {
      return html`<span class="cell-pill p-edited">${str}</span>`;
    }
    if (key === 'Flag' && str === 'Interesting') {
      return html`<span class="cell-pill p-interesting">${str}</span>`;
    }
    return val;
  }

  render() {
    const allRows = this._sortedRows;
    const useVirtual =
      allRows.length > VIRTUAL_THRESHOLD && this.viewportHeight > 0;

    let visibleRows = allRows;
    let topPad = 0;
    let bottomPad = 0;

    if (useVirtual) {
      const startIndex = Math.max(
        0,
        Math.floor(this.scrollOffset / VIRTUAL_ROW_HEIGHT) - VIRTUAL_OVERSCAN,
      );
      const visibleCount =
        Math.ceil(this.viewportHeight / VIRTUAL_ROW_HEIGHT) +
        VIRTUAL_OVERSCAN * 2;
      const endIndex = Math.min(allRows.length, startIndex + visibleCount);
      visibleRows = allRows.slice(startIndex, endIndex);
      topPad = startIndex * VIRTUAL_ROW_HEIGHT;
      bottomPad = (allRows.length - endIndex) * VIRTUAL_ROW_HEIGHT;
    }

    return html`
      <table>
        <colgroup>
          ${this.columnWidths.map(
            w =>
              html`<col
                ${ref(el => {
                  if (el instanceof HTMLElement) {
                    el.style.width = `${w}px`;
                  }
                })}
              />`,
          )}
        </colgroup>
        <thead>
          <tr>
            ${this.headers.map(
              (header, index) => html`
                <th
                  class="${this.sortable ? 'sortable' : ''}"
                  @click=${() => this._onHeaderClick(header.Key)}
                >
                  ${header.Label}${this.sortKey === header.Key
                    ? html`<span class="sort-indicator" aria-hidden="true"
                        >${this.sortDir === 'asc' ? '▲' : '▼'}</span
                      >`
                    : ''}
                  <div
                    class="resizer ${this.resizingColIndex === index
                      ? 'active'
                      : ''}"
                    @click=${(e: MouseEvent) => e.stopPropagation()}
                    @mousedown=${(e: MouseEvent) => this._onMouseDown(e, index)}
                  ></div>
                </th>
              `,
            )}
          </tr>
        </thead>
        <tbody>
          ${topPad > 0
            ? html`<tr class="spacer" aria-hidden="true">
                <td
                  colspan="${this.headers.length}"
                  ${ref(el => {
                    if (el instanceof HTMLElement) {
                      el.style.height = `${topPad}px`;
                    }
                  })}
                ></td>
              </tr>`
            : ''}
          ${repeat(
            visibleRows,
            row => row.ID,
            row => html`
              <tr
                class="${[
                  row._rowClass ? String(row._rowClass) : '',
                  row.ID === this.selectedId ? 'selected' : '',
                ]
                  .filter(Boolean)
                  .join(' ')}"
                aria-selected="${row.ID === this.selectedId ? 'true' : 'false'}"
                @click=${() => this._selectRow(row)}
                @contextmenu=${(e: MouseEvent) =>
                  this._onRowContextMenu(e, row)}
              >
                ${this.headers.map(
                  header => html`
                    <td
                      class="${header.Key === 'ID' ||
                      header.Key === 'ResponseBytes' ||
                      header.Key === 'LengthDelta' ||
                      header.Key === 'DurationMS' ||
                      header.Key === 'Time'
                        ? 'num'
                        : ''}"
                      title="${String(row[header.Key] ?? '')}"
                    >
                      ${this._renderCell(header.Key, row[header.Key])}
                    </td>
                  `,
                )}
              </tr>
            `,
          )}
          ${bottomPad > 0
            ? html`<tr class="spacer" aria-hidden="true">
                <td
                  colspan="${this.headers.length}"
                  ${ref(el => {
                    if (el instanceof HTMLElement) {
                      el.style.height = `${bottomPad}px`;
                    }
                  })}
                ></td>
              </tr>`
            : ''}
        </tbody>
      </table>
      ${allRows.length === 0 && this.emptyMessage
        ? html`<div class="empty-state">${this.emptyMessage}</div>`
        : ''}
    `;
  }
}
