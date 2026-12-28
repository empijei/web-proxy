import { html } from 'lit';
import { fixture, expect } from '@open-wc/testing';

import {
  WaptyDecoderView,
  decodeBase64,
  decodeHTML,
  decodeHex,
  decodeJWT,
  encodeBase64,
  encodeHTML,
  encodeHex,
  gzipCompressBase64,
  gzipDecompressBase64,
  smartDecodeSelection,
} from '../src/wapty-decoder-view.js';
import '../src/wapty-decoder-view.js';

describe('WaptyDecoderView', () => {
  it('encodes and decodes Base64, Hex, HTML, JWT, and Gzip', async () => {
    expect(decodeBase64(encodeBase64('hello wapty'))).to.equal('hello wapty');
    expect(decodeHex(encodeHex('abc123'))).to.equal('abc123');
    expect(decodeHTML(encodeHTML('<a href="x">&</a>'))).to.equal(
      '<a href="x">&</a>',
    );

    const sampleJWT =
      'eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0Iiwicm9sZSI6ImFkbWluIn0.sig';
    const decodedJWT = JSON.parse(decodeJWT(sampleJWT));
    expect(decodedJWT.header.alg).to.equal('HS256');
    expect(decodedJWT.payload.role).to.equal('admin');

    const gz = await gzipCompressBase64('compressed payload text');
    expect(await gzipDecompressBase64(gz)).to.equal('compressed payload text');
  });

  it('auto-detects encodings in smartDecodeSelection', () => {
    const b64 = smartDecodeSelection('aGVsbG8gd2FwdHk=');
    expect(b64?.format).to.equal('Base64');
    expect(b64?.decoded).to.equal('hello wapty');

    const url = smartDecodeSelection('hello%20world%21');
    expect(url?.format).to.equal('URL');
    expect(url?.decoded).to.equal('hello world!');

    const jwt = smartDecodeSelection(
      'eyJhbGciOiJub25lIn0.eyJ1c2VyIjoiYm9iIn0.',
    );
    expect(jwt?.format).to.equal('JWT');
    expect(jwt?.decoded).to.include('"user": "bob"');
  });

  it('transforms input via buttons and passes a11y audit', async () => {
    const el = await fixture<WaptyDecoderView>(
      html`<wapty-decoder-view></wapty-decoder-view>`,
    );
    const input = el.shadowRoot!.querySelector(
      'textarea[aria-label="Decoder input"]',
    ) as HTMLTextAreaElement;
    input.value = 'aGVsbG8gd2FwdHk=';
    input.dispatchEvent(new Event('input'));

    const buttons = Array.from(el.shadowRoot!.querySelectorAll('button'));
    const b64DecodeBtn = buttons.find(b =>
      b.textContent?.includes('Base64 Decode'),
    )!;
    b64DecodeBtn.click();
    await Promise.resolve();
    await el.updateComplete;

    const output = el.shadowRoot!.querySelector(
      'textarea[aria-label="Decoder output"]',
    ) as HTMLTextAreaElement;
    expect(output.value).to.equal('hello wapty');

    const primaryButtons = el.shadowRoot!.querySelectorAll('button.primary');
    expect(primaryButtons.length).to.equal(1);
    expect(primaryButtons[0].textContent?.trim()).to.equal('Smart Decode');

    input.value = '&lt;script&gt;alert(1)&lt;/script&gt;';
    input.dispatchEvent(new Event('input'));
    await el.updateComplete;
    (primaryButtons[0] as HTMLButtonElement).click();
    await Promise.resolve();
    await el.updateComplete;
    expect(output.value).to.equal('<script>alert(1)</script>');
    expect(
      el.shadowRoot!.querySelector('.detected-pill')?.textContent?.trim(),
    ).to.equal('Detected: HTML');

    await expect(el).shadowDom.to.be.accessible();
  });
});
