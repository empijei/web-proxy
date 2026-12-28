import { expect, test } from '@playwright/test';
import { WaptySession } from '../harness.ts';

test.describe('Wapty MVP 2 — Target Scope & Live Interception', () => {
  let session: WaptySession;

  test.beforeEach(async () => {
    session = await WaptySession.start();
  });

  test.afterEach(async () => {
    await session.stop();
  });

  test('manages scope rules, filters history by scope, and skips out-of-scope recording', async ({
    page,
  }) => {
    await page.goto(session.uiURL);

    // Open Target Scope tab and add an Include rule for /api path prefix.
    await page.getByRole('tab', { name: 'Target Scope' }).click();
    const scopeView = page.locator('wapty-scope-view');
    await scopeView.getByLabel('Scope path prefix').fill('/api');
    await scopeView.getByRole('button', { name: 'Add Rule' }).click();

    const scopeRows = page.locator('wapty-scope-view tbody tr');
    await expect(scopeRows).toHaveCount(1);
    await expect(scopeRows.first()).toContainText('Include');
    await expect(scopeRows.first()).toContainText('/api');

    // Switch back to HTTP History and send both in-scope and out-of-scope traffic.
    await page.getByRole('tab', { name: 'HTTP History' }).click();

    await session.sendProxiedRequest({
      method: 'POST',
      path: '/api/widgets',
      headers: { 'Content-Type': 'application/json' },
      body: '{"ok":1}',
    });
    await session.sendProxiedRequest({
      method: 'GET',
      path: '/public/health',
    });

    const historyRows = page.locator('wapty-history-view wtk-table tbody tr');
    await expect(historyRows).toHaveCount(2);

    // Toggle "In-scope only" in History filter bar.
    await page.locator('wapty-history-view').getByLabel('In-scope only').check();
    await expect(historyRows).toHaveCount(1);
    await expect(historyRows.first()).toContainText('/api/widgets');

    // Enable "Record in-scope traffic only" in Target Scope and send an out-of-scope request.
    await page.getByRole('tab', { name: 'Target Scope' }).click();
    await page
      .locator('wapty-scope-view')
      .getByLabel(/Record in-scope traffic only/)
      .check();

    await session.sendProxiedRequest({
      method: 'GET',
      path: '/unrecorded/noise',
    });
    await session.sendProxiedRequest({
      method: 'POST',
      path: '/api/widgets',
      headers: { 'Content-Type': 'application/json' },
      body: '{"ok":2}',
    });

    // Uncheck "In-scope only" filter in History: only 3 entries should exist (not /unrecorded/noise).
    await page.getByRole('tab', { name: 'HTTP History' }).click();
    await page
      .locator('wapty-history-view')
      .getByLabel('In-scope only')
      .uncheck();
    await expect(historyRows).toHaveCount(3);
    await expect(page.locator('wapty-history-view wtk-table')).not.toContainText('/unrecorded/noise');
  });

  test('intercepts, edits, forwards, and drops live requests and responses', async ({
    page,
  }) => {
    await page.goto(session.uiURL);

    // Switch to Intercept tab and enable request + response interception.
    await page.getByRole('tab', { name: /^Intercept/ }).click();
    await page.getByRole('button', { name: 'Intercept is OFF' }).click();
    await expect(
      page.getByRole('button', { name: 'Intercept is ON' }),
    ).toBeVisible();
    await page.locator('wapty-intercept-view').getByLabel('Responses').check();

    // Send a POST request in the background — it should pause in the Intercept queue.
    const inflightPromise = session.sendProxiedRequest({
      method: 'POST',
      path: '/api/widgets',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ widget: 'original-widget' }),
    });

    const queueItems = page.locator('wapty-intercept-view .queue-item');
    await expect(queueItems).toHaveCount(1);
    await expect(queueItems.first()).toContainText('request');
    await expect(
      page.getByRole('tab', { name: /Intercept/ }),
    ).toContainText('1');

    // Edit request body in wtk-http-editor and Forward.
    const editor = page.locator('wapty-intercept-view wtk-http-editor textarea');
    await expect(editor).toHaveValue(/original-widget/);
    const reqText = await editor.inputValue();
    await editor.fill(reqText.replace('original-widget', 'edited-widget'));
    await page.getByRole('button', { name: 'Forward', exact: true }).click();

    // Now the response should pause in the Intercept queue with the upstream echo of edited-widget.
    await expect(queueItems).toHaveCount(1);
    await expect(queueItems.first()).toContainText('response');
    await expect(editor).toHaveValue(/edited-widget/);

    const respText = await editor.inputValue();
    await editor.fill(
      respText.replace('e2e-body-needle', 'e2e-edited-response'),
    );
    await page.getByRole('button', { name: 'Forward', exact: true }).click();

    // Verify the client received the edited response.
    const clientResp = await inflightPromise;
    expect(clientResp.statusCode).toBe(201);
    expect(clientResp.body).toContain('e2e-edited-response');
    expect(clientResp.body).toContain('edited-widget');

    // Verify History recorded BOTH original and edited request & response.
    await page.getByRole('tab', { name: 'HTTP History' }).click();
    const historyRows = page.locator('wapty-history-view wtk-table tbody tr');
    await expect(historyRows).toHaveCount(1);
    await expect(historyRows.first()).toContainText('Req/Resp');
    await historyRows.first().click();

    const requestViewer = page.locator('wapty-history-view wtk-http-viewer[mode="request"]');
    const responseViewer = page.locator('wapty-history-view wtk-http-viewer[mode="response"]');
    await expect(requestViewer).toContainText('edited-widget');
    await expect(responseViewer).toContainText('e2e-edited-response');

    await requestViewer.getByRole('button', { name: 'Original' }).click();
    await expect(requestViewer).toContainText('original-widget');

    await responseViewer.getByRole('button', { name: 'Original' }).click();
    await expect(responseViewer).toContainText('e2e-body-needle');

    // Now test dropping an intercepted request.
    await page.getByRole('tab', { name: /^Intercept/ }).click();
    const dropPromise = session.sendProxiedRequest({
      method: 'GET',
      path: '/should-be-dropped',
    });

    await expect(queueItems).toHaveCount(1);
    await page.getByRole('button', { name: 'Drop', exact: true }).click();

    const dropped = await dropPromise;
    expect(dropped.statusCode).toBe(502);
    expect(dropped.body).toContain('Dropped by Wapty intercept');
  });
});
