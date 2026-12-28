import { expect, test } from '@playwright/test';
import { WaptySession } from '../harness.ts';

test.describe('Wapty MVP 3 — Repeater', () => {
  let session: WaptySession;

  test.beforeEach(async () => {
    session = await WaptySession.start();
  });

  test.afterEach(async () => {
    await session.stop();
  });

  test('clones request from History, replays edits with history navigation, logs to History, and persists across restart', async ({
    page,
  }) => {
    await page.goto(session.uiURL);

    // Send a proxied POST request so it appears in HTTP History.
    const orig = await session.sendProxiedRequest({
      method: 'POST',
      path: '/api/widgets',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ widget: 'sprocket' }),
    });
    expect(orig.statusCode).toBe(201);

    const historyRows = page.locator('wapty-history-view wtk-table tbody tr');
    await expect(historyRows).toHaveCount(1);
    await historyRows.first().click();

    // Click "Send to Repeater" from History — should switch to Repeater tab with pre-filled request.
    await page
      .locator('wapty-history-view')
      .getByRole('button', { name: 'Send to Repeater' })
      .click();

    const repeater = page.locator('wapty-repeater-view');
    const editor = repeater.locator('wtk-http-editor textarea');
    const respViewer = repeater.locator('wtk-http-viewer[mode="response"]');

    await expect(editor).toHaveValue(/sprocket/);

    // Edit request to v1 and click Send.
    const raw1 = await editor.inputValue();
    await editor.fill(raw1.replace('sprocket', 'replayed-v1'));
    await repeater.getByRole('button', { name: 'Send', exact: true }).click();

    await expect(respViewer).toContainText('replayed-v1');
    await expect(repeater.locator('.meta-pills')).toContainText('1 / 1');
    await expect(repeater.locator('.meta-pills')).toContainText('Status 201');

    // Edit request to v2 and send again.
    const raw2 = await editor.inputValue();
    await editor.fill(raw2.replace('replayed-v1', 'replayed-v2'));
    await repeater.getByRole('button', { name: 'Send', exact: true }).click();

    await expect(respViewer).toContainText('replayed-v2');
    await expect(repeater.locator('.meta-pills')).toContainText('2 / 2');

    // Step backward and forward through send history.
    await repeater.getByRole('button', { name: 'Previous exchange' }).click();
    await expect(repeater.locator('.meta-pills')).toContainText('1 / 2');
    await expect(editor).toHaveValue(/replayed-v1/);
    await expect(respViewer).toContainText('replayed-v1');

    await repeater.getByRole('button', { name: 'Next exchange' }).click();
    await expect(repeater.locator('.meta-pills')).toContainText('2 / 2');
    await expect(respViewer).toContainText('replayed-v2');

    // Rename the Repeater tab.
    await repeater.getByRole('button', { name: 'Rename active tab' }).click();
    const renameInput = repeater.getByLabel('Rename tab');
    await renameInput.fill('Widget Replay');
    await renameInput.press('Enter');
    await expect(
      repeater.getByRole('tab', { name: 'Widget Replay' }),
    ).toBeVisible();

    // Verify replayed requests were logged to HTTP History under wapty:repeater.
    await page.getByRole('tab', { name: 'HTTP History' }).click();
    await expect(historyRows).toHaveCount(3);
    await expect(historyRows.nth(1)).toContainText('wapty:repeater');
    await expect(historyRows.nth(2)).toContainText('wapty:repeater');

    // Restart wapty on the same dataDir and verify Repeater tab + send history persisted.
    await session.restart();
    await page.goto(session.uiURL);
    await page.getByRole('tab', { name: 'Repeater' }).click();

    await expect(
      repeater.getByRole('tab', { name: 'Widget Replay' }),
    ).toBeVisible();
    await expect(repeater.locator('.meta-pills')).toContainText('2 / 2');
    await expect(respViewer).toContainText('replayed-v2');

    // Close the Repeater tab.
    await repeater.getByRole('button', { name: 'Close active tab' }).click();
    await expect(
      repeater.getByRole('button', { name: '+ New Repeater Tab' }),
    ).toBeVisible();
  });
});
