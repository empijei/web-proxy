import { expect, test } from '@playwright/test';
import { WaptySession } from '../harness.ts';

test.describe('Wapty Security Headers — Strict Nonce CSP, Trusted Types, COOP & COEP', () => {
  let session: WaptySession;

  test.beforeEach(async () => {
    session = await WaptySession.start();
  });

  test.afterEach(async () => {
    await session.stop();
  });

  test('enforces strict nonce-only CSP, Trusted Types, COOP/COEP with zero violations across all tabs', async ({
    page,
  }) => {
    const consoleErrors: string[] = [];
    const pageErrors: string[] = [];
    const cspViolations: Array<{
      violatedDirective: string;
      blockedURI: string;
      sample: string;
    }> = [];

    page.on('console', msg => {
      if (msg.type() === 'error') {
        consoleErrors.push(msg.text());
      }
    });
    page.on('pageerror', err => {
      pageErrors.push(String(err));
    });

    await page.addInitScript(() => {
      const violations: Array<{
        violatedDirective: string;
        blockedURI: string;
        sample: string;
      }> = [];
      (window as unknown as Record<string, unknown>).__cspViolations =
        violations;
      document.addEventListener('securitypolicyviolation', e => {
        violations.push({
          violatedDirective: e.violatedDirective,
          blockedURI: e.blockedURI,
          sample: e.sample,
        });
      });
    });

    const resp1 = await page.goto(session.uiURL);
    expect(resp1).not.toBeNull();
    const h1 = resp1!.headers();

    // Verify all strict security headers on the document response.
    expect(h1['cross-origin-opener-policy']).toBe('same-origin');
    expect(h1['cross-origin-embedder-policy']).toBe('require-corp');
    expect(h1['cross-origin-resource-policy']).toBe('same-origin');
    expect(h1['x-content-type-options']).toBe('nosniff');
    expect(h1['x-frame-options']).toBe('DENY');
    expect(h1['referrer-policy']).toBe('no-referrer');
    expect(h1['x-permitted-cross-domain-policies']).toBe('none');
    expect(h1['permissions-policy']).toContain('camera=()');
    expect(h1['cache-control']).toBe('no-store');

    const csp1 = h1['content-security-policy'];
    expect(csp1).toContain("default-src 'none'");
    expect(csp1).toContain("base-uri 'none'");
    expect(csp1).toContain("object-src 'none'");
    expect(csp1).toContain("frame-ancestors 'none'");
    expect(csp1).toContain("require-trusted-types-for 'script'");
    expect(csp1).toContain('trusted-types lit-html');
    expect(csp1).not.toContain('unsafe-inline');
    expect(csp1).not.toContain('unsafe-eval');

    const nonceMatch1 = csp1.match(
      /script-src 'nonce-([A-Za-z0-9+/=]+)' 'strict-dynamic'/,
    );
    expect(nonceMatch1).not.toBeNull();
    expect(csp1).toContain(`style-src 'nonce-${nonceMatch1![1]}'`);

    // COOP + COEP must make the browsing context cross-origin isolated.
    expect(await page.evaluate(() => window.crossOriginIsolated)).toBe(true);

    // Trusted Types must genuinely block raw innerHTML assignment in Chrome.
    const ttBlocked = await page.evaluate(() => {
      try {
        const div = document.createElement('div');
        div.innerHTML = '<b>blocked</b>';
        return false;
      } catch {
        return true;
      }
    });
    expect(ttBlocked).toBe(true);

    // Clear the intentional test violation triggered by the probe above, then exercise the real UI.
    await page.evaluate(() => {
      (
        window as unknown as { __cspViolations: unknown[] }
      ).__cspViolations.length = 0;
    });
    consoleErrors.length = 0;

    // Exercise traffic, right-click context menu, dark theme toggle, and all 11 tabs.
    await session.sendProxiedRequest({
      method: 'POST',
      path: '/api/widgets',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ check: 'csp' }),
    });
    const histRows = page.locator('wapty-history-view wtk-table tbody tr');
    await expect(histRows).toHaveCount(1);
    await histRows.first().click();
    await histRows.first().click({ button: 'right' });
    await page
      .locator('wapty-history-view')
      .getByRole('button', { name: 'Highlight Yellow' })
      .click();

    await page.getByRole('button', { name: 'Toggle color theme' }).click();

    const tabNames = [
      /^Intercept/,
      'Repeater',
      'Fuzzer',
      /^Findings/,
      'Site Map',
      'Target Scope',
      'Match & Replace',
      'Decoder',
      'WebSockets',
      'AI / MCP',
      'HTTP History',
    ];
    for (const name of tabNames) {
      await page.getByRole('tab', { name }).click();
    }

    const observed = await page.evaluate(
      () =>
        (
          window as unknown as {
            __cspViolations: Array<{
              violatedDirective: string;
              blockedURI: string;
              sample: string;
            }>;
          }
        ).__cspViolations,
    );
    cspViolations.push(...observed);

    expect(cspViolations).toEqual([]);
    expect(consoleErrors).toEqual([]);
    expect(pageErrors).toEqual([]);

    // Verify a reload generates a distinct cryptographic CSP nonce.
    const resp2 = await page.reload();
    const csp2 = resp2!.headers()['content-security-policy'];
    const nonceMatch2 = csp2.match(
      /script-src 'nonce-([A-Za-z0-9+/=]+)' 'strict-dynamic'/,
    );
    expect(nonceMatch2).not.toBeNull();
    expect(nonceMatch2![1]).not.toBe(nonceMatch1![1]);

    // Verify Cross-Origin Request Protection blocks cross-site POST to /mcp
    // and Fetch-metadata guard blocks cross-site GET to /api/fuzzer/run.
    const csrfRes = await page.request.post(`${session.uiURL}/mcp`, {
      headers: {
        'Sec-Fetch-Site': 'cross-site',
        Origin: 'https://evil.example',
        'Content-Type': 'application/json',
      },
      data: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'ping' }),
    });
    expect(csrfRes.status()).toBe(403);

    const crossGetRes = await page.request.get(
      `${session.uiURL}/api/fuzzer/run`,
      {
        headers: {
          'Sec-Fetch-Site': 'cross-site',
        },
      },
    );
    expect(crossGetRes.status()).toBe(403);

    // Verify HostGuard blocks DNS rebinding Host headers.
    const rebindRes = await page.request.get(`${session.uiURL}/api/session`, {
      headers: { Host: 'evil.rebind.example:8080' },
    });
    expect(rebindRes.status()).toBe(403);

    // Verify header AI: Active / Read-Only pill stays in sync with AI / MCP tab checkbox.
    const aiPill = page.getByRole('button', {
      name: 'Toggle AI agent active requests',
    });
    await expect(aiPill).toHaveText('AI: Active');
    await page.getByRole('tab', { name: 'AI / MCP' }).click();
    const activeCheckbox = page
      .locator('wapty-ai-view')
      .getByLabel('Allow AI agents to execute active HTTP replay requests');
    await expect(activeCheckbox).toBeChecked();

    await aiPill.click();
    await expect(aiPill).toHaveText('AI: Read-Only');
    await expect(activeCheckbox).not.toBeChecked();

    await activeCheckbox.click();
    await expect(activeCheckbox).toBeChecked();
    await expect(aiPill).toHaveText('AI: Active');
  });

  test('unlocks bearer-token-protected UI via HttpOnly cookie login and rejects ?token= URLs', async ({
    page,
  }) => {
    const authSession = await WaptySession.start({
      authToken: 'e2e-secret-token',
    });
    try {
      await authSession.sendProxiedRequest({ path: '/protected-check' });

      // Direct ?token= query param must be rejected with 401.
      const queryAuth = await page.request.get(
        `${authSession.uiURL}/api/export/har?token=e2e-secret-token`,
      );
      expect(queryAuth.status()).toBe(401);

      await page.goto(authSession.uiURL);

      const tokenInput = page.getByLabel('Bearer auth token');
      await expect(tokenInput).toBeVisible();
      await tokenInput.fill('e2e-secret-token');
      await page.getByRole('button', { name: 'Unlock' }).click();

      await expect(tokenInput).toBeHidden();
      const histRows = page.locator('wapty-history-view wtk-table tbody tr');
      await expect(histRows).toHaveCount(1);
      await expect(histRows.first()).toContainText('/protected-check');

      // Session cookie must be HttpOnly (not visible to document.cookie).
      const visibleCookies = await page.evaluate(() => document.cookie);
      expect(visibleCookies).not.toContain('wapty_session');

      // Clicking Lock logs out via POST /api/auth/logout and restores the 401 unlock banner.
      await page.getByRole('button', { name: 'Lock session' }).click();
      await expect(page.getByLabel('Bearer auth token')).toBeVisible();
    } finally {
      await authSession.stop();
    }
  });
});
