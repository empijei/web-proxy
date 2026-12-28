import { html } from 'lit';
import { fixture, expect } from '@open-wc/testing';

import { buildCurlCommand, WTKHTTPViewer } from '../src/wtk-http-viewer.js';
import '../src/wtk-http-viewer.js';

describe('WTKHTTPViewer', () => {
  const sampleReq = [
    'POST /api/items?a=1 HTTP/1.1',
    'Host: example.com',
    'Content-Type: application/json',
    'Content-Length: 16',
    '',
    '{"hello":"world"}',
  ].join('\r\n');

  it('pretty-prints JSON body and toggles raw view', async () => {
    const el = await fixture<WTKHTTPViewer>(html`
      <wtk-http-viewer
        title="Request"
        mode="request"
        .original=${sampleReq}
      ></wtk-http-viewer>
    `);

    const pres = el.shadowRoot!.querySelectorAll('pre');
    expect(pres.length).to.equal(2);
    expect(pres[1].textContent).to.contain('"hello": "world"');

    const rawBtn = Array.from(el.shadowRoot!.querySelectorAll('button')).find(
      b => b.textContent?.trim() === 'Raw',
    )!;
    rawBtn.click();
    await el.updateComplete;

    const rawPre = el.shadowRoot!.querySelector('pre')!;
    expect(rawPre.textContent).to.equal(sampleReq);
  });

  it('dechunks and pretty-prints chunked JSON responses', async () => {
    const chunkedResp = [
      'HTTP/1.1 200 OK',
      'Transfer-Encoding: chunked',
      'Content-Type: application/json',
      '',
      '11',
      '{"ok":true,"n":1}',
      '0',
      '',
      '',
    ].join('\r\n');

    const el = await fixture<WTKHTTPViewer>(html`
      <wtk-http-viewer
        title="Response"
        mode="response"
        .original=${chunkedResp}
      ></wtk-http-viewer>
    `);

    const pres = el.shadowRoot!.querySelectorAll('pre');
    expect(pres.length).to.equal(2);
    expect(pres[1].textContent).to.contain('"ok": true');
    expect(pres[1].textContent).to.contain('"n": 1');
  });

  it('builds a safe curl command using --data-raw and -- separator', () => {
    const cmd = buildCurlCommand(sampleReq, 'https');
    expect(cmd).to.contain("curl -i -s -k -X 'POST'");
    expect(cmd).to.contain("-H 'Content-Type: application/json'");
    expect(cmd).to.not.contain('Content-Length');
    expect(cmd).to.contain('--data-raw \'{"hello":"world"}\'');
    expect(cmd).to.not.contain('--data-binary');
    expect(cmd).to.contain("-- 'https://example.com/api/items?a=1'");

    // Leading '@' in body must use --data-raw so curl never reads local files.
    const fileBodyReq = [
      'POST /upload HTTP/1.1',
      'Host: example.com',
      '',
      '@/etc/passwd',
    ].join('\r\n');
    const fileCmd = buildCurlCommand(fileBodyReq, 'https');
    expect(fileCmd).to.contain("--data-raw '@/etc/passwd'");
    expect(fileCmd).to.not.contain('--data-binary');
  });

  it('only renders raster image previews and blocks image/svg+xml data URIs', async () => {
    const svgResp = [
      'HTTP/1.1 200 OK',
      'Content-Type: image/svg+xml',
      '',
      '<svg xmlns="http://www.w3.org/2000/svg"></svg>',
    ].join('\r\n');
    const el = await fixture<WTKHTTPViewer>(html`
      <wtk-http-viewer
        title="Response"
        mode="response"
        .original=${svgResp}
      ></wtk-http-viewer>
    `);
    expect(el.shadowRoot!.querySelector('img')).to.equal(null);
  });

  it('passes the a11y audit', async () => {
    const el = await fixture<WTKHTTPViewer>(html`
      <wtk-http-viewer
        title="Request"
        mode="request"
        .original=${sampleReq}
      ></wtk-http-viewer>
    `);
    await expect(el).shadowDom.to.be.accessible();
  });
});
