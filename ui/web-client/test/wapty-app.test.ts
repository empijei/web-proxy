import { html } from 'lit';
import { fixture, expect } from '@open-wc/testing';

import type { WaptyApp } from '../src/wapty-app.js';
import '../src/wapty-app.js';

describe('WaptyApp', () => {
  let element: WaptyApp;
  beforeEach(async () => {
    element = await fixture(
      html`<wapty-app .autoConnect=${false}></wapty-app>`,
    );
  });

  it('renders header and CA download link', () => {
    const link = element.shadowRoot!.querySelector('a[href="/ca.crt"]');
    expect(link).to.exist;
  });

  it('passes the a11y audit', async () => {
    await expect(element).shadowDom.to.be.accessible();
  });
});
