import { html } from 'lit';
import { fixture, expect } from '@open-wc/testing';

import type { RowSelectDetail, WTKTable } from '../src/wtk-table.js';
import '../src/wtk-table.js';

describe('WTKTable', () => {
  let element: WTKTable;

  const testTableData = [
    { ID: 1, name: 'Item', count: 5, status: 'Active' },
    { ID: 2, name: 'Alpha', count: 2, status: 'Pending' },
  ];

  const testTableHeaders = [
    { Key: 'ID', Label: '#' },
    { Key: 'name', Label: 'Name' },
    { Key: 'count', Label: 'Amt' },
    { Key: 'status', Label: 'Status' },
  ];

  beforeEach(async () => {
    element = await fixture(html`
      <wtk-table
        .headers="${testTableHeaders}"
        .rows="${testTableData}"
      ></wtk-table>
    `);
  });

  it('is defined', () => {
    const el = document.createElement('wtk-table');
    expect(el).to.be.instanceOf(customElements.get('wtk-table'));
  });

  it('renders headers correctly', () => {
    const ths = element.shadowRoot!.querySelectorAll('th');
    expect(ths.length).to.equal(testTableHeaders.length);
    testTableHeaders.forEach((header, i) => {
      expect(ths[i].textContent?.trim()).to.contain(header.Label);
    });
  });

  it('renders rows correctly', () => {
    const trs = element.shadowRoot!.querySelectorAll('tbody tr');
    expect(trs.length).to.equal(testTableData.length);
  });

  it('renders cell content correctly', async () => {
    const data = [{ ID: 2, name: 'Test Item', count: 10, status: 'Pending' }];
    element.rows = data;
    await element.updateComplete;

    const cells = element.shadowRoot!.querySelectorAll('tbody td');
    expect(cells[0].textContent?.trim()).to.equal('2');
    expect(cells[1].textContent?.trim()).to.equal('Test Item');
    expect(cells[2].textContent?.trim()).to.equal('10');
    expect(cells[3].textContent?.trim()).to.equal('Pending');
  });

  it('initializes column widths', () => {
    const cols = element.shadowRoot!.querySelectorAll('col');
    expect(cols.length).to.equal(testTableHeaders.length);
    cols.forEach(col => {
      expect(col.style.width).to.equal('150px');
    });
  });

  it('updates column width on resize', async () => {
    const resizer = element.shadowRoot!.querySelector(
      '.resizer',
    ) as HTMLElement;

    const cols = element.shadowRoot!.querySelectorAll('col');
    const initialWidth = parseInt(cols[0].style.width, 10);

    resizer.dispatchEvent(new MouseEvent('mousedown', { clientX: 100 }));
    document.dispatchEvent(new MouseEvent('mousemove', { clientX: 150 }));
    await element.updateComplete;

    expect(cols[0].style.width).to.equal(`${initialWidth + 50}px`);

    document.dispatchEvent(new MouseEvent('mouseup'));
  });

  it('enforces minimum column width', async () => {
    const resizer = element.shadowRoot!.querySelector(
      '.resizer',
    ) as HTMLElement;

    resizer.dispatchEvent(new MouseEvent('mousedown', { clientX: 500 }));
    document.dispatchEvent(new MouseEvent('mousemove', { clientX: 100 }));
    await element.updateComplete;

    const cols = element.shadowRoot!.querySelectorAll('col');
    expect(cols[0].style.width).to.equal('50px');

    document.dispatchEvent(new MouseEvent('mouseup'));
  });

  it('emits row-select on click and supports keyboard navigation', async () => {
    const selected: number[] = [];
    element.addEventListener('row-select', e => {
      selected.push((e as CustomEvent<RowSelectDetail>).detail.id);
    });

    const rows = element.shadowRoot!.querySelectorAll(
      'tbody tr',
    ) as NodeListOf<HTMLTableRowElement>;
    rows[0].click();
    await element.updateComplete;

    expect(selected).to.deep.equal([1]);
    expect(element.selectedId).to.equal(1);

    element.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown' }));
    await element.updateComplete;

    expect(selected).to.deep.equal([1, 2]);
    expect(element.selectedId).to.equal(2);
  });

  it('sorts rows when clicking column header', async () => {
    const ths = element.shadowRoot!.querySelectorAll(
      'th',
    ) as NodeListOf<HTMLTableCellElement>;
    ths[1].click(); // sort by name asc
    await element.updateComplete;

    const firstRowCells = element.shadowRoot!.querySelectorAll(
      'tbody tr:first-child td',
    );
    expect(firstRowCells[1].textContent?.trim()).to.equal('Alpha');
  });
});
