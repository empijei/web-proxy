import { execFileSync } from 'node:child_process';
import { expect, test } from '@playwright/test';
import { WAPTY_BIN } from '../global-setup.ts';
import { WaptySession } from '../harness.ts';

async function callMCP(
  uiURL: string,
  name: string,
  args: Record<string, unknown>,
): Promise<{ isError?: boolean; text: string }> {
  const res = await fetch(`${uiURL}/mcp`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      jsonrpc: '2.0',
      id: 1,
      method: 'tools/call',
      params: { name, arguments: args },
    }),
  });
  expect(res.ok).toBe(true);
  const rpc = (await res.json()) as {
    result: { isError?: boolean; content: Array<{ text: string }> };
  };
  return {
    isError: rpc.result.isError,
    text: rpc.result.content[0]?.text ?? '',
  };
}

test.describe('Wapty MVP 5 — Site Map, Match & Replace, Decoder, Fuzzer & Export', () => {
  let session: WaptySession;

  test.beforeEach(async () => {
    session = await WaptySession.start();
  });

  test.afterEach(async () => {
    await session.stop();
  });

  test('exercises Site Map, Match & Replace, Decoder, Fuzzer (UI + MCP), and HAR/Markdown Export', async ({
    page,
  }) => {
    await page.goto(session.uiURL);

    // 1. Seed proxied traffic so Site Map and Export have entries.
    const r1 = await session.sendProxiedRequest({
      method: 'POST',
      path: '/api/widgets?view=full',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: 'gear' }),
    });
    expect(r1.statusCode).toBe(201);

    const historyRows = page.locator('wapty-history-view wtk-table tbody tr');
    await expect(historyRows).toHaveCount(1);

    // 2. Site Map: refresh, verify host & endpoint, click "+ Include Host", verify in Target Scope.
    await page.getByRole('tab', { name: 'Site Map' }).click();
    const sitemapView = page.locator('wapty-sitemap-view');
    await sitemapView.getByRole('button', { name: 'Refresh' }).click();
    await expect(sitemapView).toContainText('/api/widgets');
    await expect(sitemapView).toContainText('view');

    await sitemapView.getByRole('button', { name: '+ Include Host' }).click();
    await expect(sitemapView).toContainText('Included');

    await page.getByRole('tab', { name: 'Target Scope' }).click();
    await expect(page.locator('wapty-scope-view')).toContainText('127.0.0.1');

    // 3. Match & Replace: add a response body rewrite rule and verify proxied traffic is rewritten.
    await page.getByRole('tab', { name: 'Match & Replace' }).click();
    const rewriteView = page.locator('wapty-rewrite-view');
    await rewriteView.getByLabel('Rewrite phase').selectOption('response');
    await rewriteView.getByLabel('Rewrite target').selectOption('body');
    await rewriteView.getByLabel('Match pattern').fill('restarted-ok');
    await rewriteView.getByLabel('Replacement value').fill('rewritten-by-wapty');
    await rewriteView.getByLabel('Rewrite comment').fill('e2e body rewrite');
    await rewriteView.getByRole('button', { name: 'Add Rule' }).click();
    await expect(rewriteView).toContainText('e2e body rewrite');

    const r2 = await session.sendProxiedRequest({ path: '/after-restart' });
    expect(r2.statusCode).toBe(200);
    expect(r2.body).toBe('rewritten-by-wapty');

    await page.getByRole('tab', { name: 'HTTP History' }).click();
    await expect(historyRows).toHaveCount(2);
    await expect(historyRows.nth(1)).toContainText('Resp');

    // 4. Decoder: decode Base64 and a JWT.
    await page.getByRole('tab', { name: 'Decoder' }).click();
    const decoderView = page.locator('wapty-decoder-view');
    await decoderView.getByLabel('Decoder input').fill('aGVsbG8gd2FwdHk=');
    await decoderView.getByRole('button', { name: 'Base64 Decode' }).click();
    await expect(decoderView.getByLabel('Decoder output')).toHaveValue(
      'hello wapty',
    );

    const sampleJWT =
      'eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiI0MiIsInJvbGUiOiJhZG1pbiJ9.sig';
    await decoderView.getByLabel('Decoder input').fill(sampleJWT);
    await decoderView.getByRole('button', { name: 'Decode JWT' }).click();
    await expect(decoderView.getByLabel('Decoder output')).toHaveValue(
      /"role": "admin"/,
    );

    // 5. Fuzzer UI: fuzz local target server with 3 payloads, inspect interesting 201 row.
    await page.getByRole('tab', { name: 'Fuzzer' }).click();
    const fuzzerView = page.locator('wapty-fuzzer-view');
    await fuzzerView.getByLabel('Fuzzer scheme').selectOption('http');
    await fuzzerView.getByLabel('Fuzzer host').fill('127.0.0.1');
    await fuzzerView.getByLabel('Fuzzer port').fill(String(session.targetPort));
    await fuzzerView
      .getByLabel('Custom fuzz payloads')
      .fill('hello\napi/widgets\nafter-restart');
    await fuzzerView.getByRole('button', { name: 'Start Fuzz' }).click();

    const fuzzRows = fuzzerView.locator('wtk-table tbody tr');
    await expect(fuzzRows).toHaveCount(3);
    await expect(fuzzerView).toContainText('201');
    await expect(fuzzerView).toContainText('Interesting');

    await fuzzRows.filter({ hasText: 'api/widgets' }).click();
    await expect(fuzzerView.locator('wtk-http-viewer')).toContainText(
      'e2e-body-needle',
    );

    // 6. MCP fuzz_request tool runs bounded sweep against in-scope target.
    const mcpFuzz = await callMCP(session.uiURL, 'fuzz_request', {
      scheme: 'http',
      host: '127.0.0.1',
      port: session.targetPort,
      raw_request: 'GET /§p§ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n',
      payloads: ['hello', 'api/widgets'],
      max_requests_per_sec: 100,
    });
    expect(mcpFuzz.isError).toBeFalsy();
    expect(mcpFuzz.text).toContain('"total": 2');

    // 7. Export HAR 1.2 + Markdown report via HTTP and CLI.
    const finding = await callMCP(session.uiURL, 'report_finding', {
      title: 'Exported Test Finding',
      severity: 'medium',
      summary: 'Confirmed via MVP 5 E2E.',
      evidence_ids: [1],
      agent_name: 'claude',
    });
    expect(finding.isError).toBeFalsy();

    const harRes = await fetch(`${session.uiURL}/api/export/har`);
    expect(harRes.ok).toBe(true);
    const har = (await harRes.json()) as {
      log: { version: string; entries: unknown[] };
    };
    expect(har.log.version).toBe('1.2');
    expect(har.log.entries.length).toBeGreaterThanOrEqual(2);

    const mdRes = await fetch(`${session.uiURL}/api/export/report.md`);
    expect(mdRes.ok).toBe(true);
    const mdText = await mdRes.text();
    expect(mdText).toContain('Exported Test Finding');
    expect(mdText).toContain('RoundTrip #1');

    const cliHar = execFileSync(
      WAPTY_BIN,
      ['export', 'har', '-ui', session.uiURL],
      { encoding: 'utf8' },
    );
    expect(JSON.parse(cliHar).log.version).toBe('1.2');

    const cliReport = execFileSync(
      WAPTY_BIN,
      ['export', 'report', '-ui', session.uiURL],
      { encoding: 'utf8' },
    );
    expect(cliReport).toContain('Exported Test Finding');
  });
});
