import { expect, test } from '@playwright/test';
import { WaptySession } from '../harness.ts';

test.describe('Wapty MVP 1 — Live HTTP History Viewer', () => {
  let session: WaptySession;

  test.beforeEach(async () => {
    session = await WaptySession.start();
  });

  test.afterEach(async () => {
    await session.stop();
  });

  test('streams live traffic via SSE, inspects pretty/raw HTTP, searches SQLite, and persists across restart', async ({
    page,
    request,
  }) => {
    // Open the embedded Web UI before generating traffic to verify live SSE updates.
    await page.goto(session.uiURL);
    await expect(page.getByRole('heading', { name: 'Wapty' })).toBeVisible();
    await expect(page.locator('wapty-history-view .status-pill')).toContainText('Live: 0 / 0');

    // Generate proxied GET and POST requests.
    const res1 = await session.sendProxiedRequest({
      method: 'GET',
      path: '/hello?foo=bar',
    });
    expect(res1.statusCode).toBe(200);

    const res2 = await session.sendProxiedRequest({
      method: 'POST',
      path: '/api/widgets',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ widget: 'sprocket' }),
    });
    expect(res2.statusCode).toBe(201);

    // Rows stream into wtk-table automatically via SSE.
    const rows = page.locator('wapty-history-view wtk-table tbody tr');
    await expect(rows).toHaveCount(2);
    await expect(rows.nth(0)).toContainText('/hello?foo=bar');
    await expect(rows.nth(1)).toContainText('POST');
    await expect(rows.nth(1)).toContainText('/api/widgets');
    await expect(rows.nth(1)).toContainText('201');

    // Click the POST row and verify Request & Response viewers load from /api/history/entry.
    await rows.nth(1).click();
    const requestViewer = page.locator('wapty-history-view wtk-http-viewer[mode="request"]');
    const responseViewer = page.locator('wapty-history-view wtk-http-viewer[mode="response"]');

    await expect(requestViewer).toContainText(/POST .*\/api\/widgets HTTP\/1\.1/);
    await expect(requestViewer).toContainText('"widget": "sprocket"');
    await expect(responseViewer).toContainText('"secret": "e2e-body-needle"');

    // Switch request viewer to Raw mode.
    await requestViewer.getByRole('button', { name: 'Raw' }).click();
    await expect(requestViewer).toContainText('{"widget":"sprocket"}');

    // Server-side SQLite body search via /api/history/search.
    const searchInput = page.getByLabel('Search requests and responses');
    await searchInput.fill('e2e-body-needle');
    await searchInput.press('Enter');

    await expect(page.locator('wapty-history-view .status-pill')).toContainText('Search: 1 matches');
    await expect(rows).toHaveCount(1);
    await expect(rows.nth(0)).toContainText('/api/widgets');

    // Clear search filters returns to live view.
    await page.getByRole('button', { name: 'Clear' }).click();
    await expect(page.locator('wapty-history-view .status-pill')).toContainText('Live: 2 / 2');
    await expect(rows).toHaveCount(2);

    // Verify /ca.crt download works cleanly (and isn't hijacked by sw.js).
    const caRes = await request.get(`${session.uiURL}/ca.crt`);
    expect(caRes.status()).toBe(200);
    expect(caRes.headers()['content-type']).toContain('application/x-x509-ca-cert');
    expect(await caRes.text()).toContain('BEGIN CERTIFICATE');

    // Restart wapty on the same dataDir and send a 3rd request.
    await session.restart();
    const res3 = await session.sendProxiedRequest({
      method: 'GET',
      path: '/after-restart',
    });
    expect(res3.statusCode).toBe(200);

    // Navigate to the restarted UI and verify persisted + new entries with monotonic IDs.
    await page.goto(session.uiURL);
    await expect(rows).toHaveCount(3);
    await expect(rows.nth(0)).toContainText('/hello?foo=bar');
    await expect(rows.nth(1)).toContainText('/api/widgets');
    await expect(rows.nth(2)).toContainText('/after-restart');

    // Clicking persisted entry #2 still loads its full response body from SQLite.
    await rows.nth(1).click();
    await expect(responseViewer).toContainText('e2e-body-needle');
  });
});
