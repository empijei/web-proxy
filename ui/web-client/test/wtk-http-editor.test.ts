import { html } from 'lit';
import { fixture, expect } from '@open-wc/testing';

import type { WTKHTTPEditor } from '../src/wtk-http-editor.js';
import '../src/wtk-http-editor.js';

describe('WTKHTTPEditor', () => {
  const sample = 'POST /api HTTP/1.1\r\nHost: example.com\r\n\r\n{"a":1}';

  it('tracks dirty state, emits value-change, and reverts edits', async () => {
    const el = await fixture<WTKHTTPEditor>(html`
      <wtk-http-editor
        title="Request"
        .original=${sample}
        .value=${sample}
      ></wtk-http-editor>
    `);

    expect(el.isDirty).to.be.false;
    const changes: string[] = [];
    el.addEventListener('value-change', e => {
      changes.push((e as CustomEvent<{ value: string }>).detail.value);
    });

    const ta = el.shadowRoot!.querySelector('textarea')!;
    ta.value = `${sample}2`;
    ta.dispatchEvent(new Event('input'));
    await el.updateComplete;

    expect(el.isDirty).to.be.true;
    expect(changes).to.deep.equal([`${sample.replace(/\r\n/g, '\n')}2`]);

    const revertBtn = Array.from(el.shadowRoot!.querySelectorAll('button')).find(
      b => b.textContent?.trim() === 'Revert',
    )!;
    revertBtn.click();
    await el.updateComplete;

    expect(el.isDirty).to.be.false;
    expect(el.value).to.equal(sample);
  });

  it('dispatches editor-forward and editor-drop on keyboard shortcuts', async () => {
    const el = await fixture<WTKHTTPEditor>(html`
      <wtk-http-editor
        title="Request"
        .original=${sample}
        .value=${sample}
      ></wtk-http-editor>
    `);

    let forwarded = 0;
    let dropped = 0;
    el.addEventListener('editor-forward', () => {
      forwarded += 1;
    });
    el.addEventListener('editor-drop', () => {
      dropped += 1;
    });

    const ta = el.shadowRoot!.querySelector('textarea')!;
    ta.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true }),
    );
    ta.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Backspace',
        ctrlKey: true,
        shiftKey: true,
      }),
    );

    expect(forwarded).to.equal(1);
    expect(dropped).to.equal(1);
  });

  it('passes the a11y audit', async () => {
    const el = await fixture<WTKHTTPEditor>(html`
      <wtk-http-editor
        title="Request"
        .original=${sample}
        .value=${sample}
      ></wtk-http-editor>
    `);
    await expect(el).shadowDom.to.be.accessible();
  });
});
