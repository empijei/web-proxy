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

  it('keeps active project selected when projects and projectName update together', async () => {
    const app = element as unknown as {
      projectName: string;
      projects: string[];
      updateComplete: Promise<boolean>;
    };
    app.projectName = 'acme-demo';
    app.projects = ['acme-demo', 'default'];
    await app.updateComplete;
    const select = element.shadowRoot!.querySelector(
      '.project-select',
    ) as HTMLSelectElement;
    expect(select.value).to.equal('acme-demo');
    expect(select.selectedOptions[0]?.textContent?.trim()).to.equal(
      'Project: acme-demo',
    );
  });

  it('renders the Findings tab without a badge', async () => {
    const tabs = element.shadowRoot!.querySelector('wtk-tabs');
    expect(tabs).to.exist;
    const findingsTab = Array.from(
      tabs!.shadowRoot!.querySelectorAll<HTMLButtonElement>('button[role="tab"]'),
    ).find(btn => btn.textContent?.trim() === 'Findings');
    expect(findingsTab).to.exist;
    expect(findingsTab!.querySelector('.tab-badge')).to.not.exist;
  });

  it('passes the a11y audit', async () => {
    await expect(element).shadowDom.to.be.accessible();
  });
});
