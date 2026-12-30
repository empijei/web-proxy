import { execFileSync } from 'node:child_process';
import http from 'node:http';
import net from 'node:net';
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

function buildMaskedTextFrame(text: string): Buffer {
  const payload = Buffer.from(text, 'utf8');
  const mask = Buffer.from([0x11, 0x22, 0x33, 0x44]);
  const masked = Buffer.alloc(payload.length);
  for (let i = 0; i < payload.length; i += 1) {
    masked[i] = payload[i] ^ mask[i % 4];
  }
  return Buffer.concat([
    Buffer.from([0x81, 0x80 | payload.length]),
    mask,
    masked,
  ]);
}

function buildUnmaskedTextFrame(text: string): Buffer {
  const payload = Buffer.from(text, 'utf8');
  return Buffer.concat([Buffer.from([0x81, payload.length]), payload]);
}

test.describe('Wapty MVP 6 — Daily-Driver Polish, Diffing, Projects, WebSockets & Browser Launcher', () => {
  let session: WaptySession;

  test.beforeEach(async () => {
    session = await WaptySession.start();
  });

  test.afterEach(async () => {
    await session.stop();
  });

  test('exercises History noise filters, Comparer, Hex view, Live Project Switching, WebSockets, MCP tools & browser launcher', async ({
    page,
  }) => {
    await page.goto(session.uiURL);

    // 1. Send API POST, plain GET, JS bundle, plus CSS/image assets.
    // By default, CSS and images are NOT stored in Wapty state, while JS IS stored.
    await session.sendProxiedRequest({
      method: 'POST',
      path: '/api/widgets',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ item: 'alpha' }),
    });
    await session.sendProxiedRequest({
      method: 'GET',
      path: '/after-restart',
    });
    await session.sendProxiedRequest({
      method: 'GET',
      path: '/static/bundle.js',
    });
    const cssResp = await session.sendProxiedRequest({
      method: 'GET',
      path: '/static/theme.css',
    });
    expect(cssResp.statusCode).toBe(200);
    const pngResp = await session.sendProxiedRequest({
      method: 'GET',
      path: '/static/logo.png',
    });
    expect(pngResp.statusCode).toBe(200);

    const histView = page.locator('wapty-history-view');
    const histRows = histView.locator('wtk-table tbody tr');
    await expect(histRows).toHaveCount(3);
    await expect(histView.locator('wtk-table')).toContainText('/static/bundle.js');
    await expect(histView.locator('wtk-table')).not.toContainText('/static/theme.css');
    await expect(histView.locator('wtk-table')).not.toContainText('/static/logo.png');

    // 2. Disable "Skip storing static media & CSS" in Target Scope, fetch CSS again,
    // and verify the default-ON "Hide static" History filter hides it until unchecked.
    await page.getByRole('tab', { name: 'Target Scope' }).click();
    const skipStaticCheckbox = page
      .locator('wapty-scope-view')
      .getByLabel(/Skip storing static media/);
    await expect(skipStaticCheckbox).toBeChecked();
    await skipStaticCheckbox.uncheck();

    await page.getByRole('tab', { name: 'HTTP History' }).click();
    await expect(histView.getByLabel('Hide static')).toBeChecked();

    await session.sendProxiedRequest({
      method: 'GET',
      path: '/static/theme.css',
    });
    // Still hidden while "Hide static" is checked by default.
    await expect(histRows).toHaveCount(3);
    await histView.getByLabel('Hide static').uncheck();
    await expect(histRows).toHaveCount(4);
    await expect(histView.locator('wtk-table')).toContainText('/static/theme.css');
    await histView.getByLabel('Hide static').check();
    await expect(histRows).toHaveCount(3);

    // 3. Compare entry #1 and #2 via Compare button & inspect Hex mode.
    await histRows.nth(0).click();
    await histView.getByRole('button', { name: 'Compare' }).click();
    await histRows.nth(1).click();
    await histView.getByRole('button', { name: /Compare #1 vs #2/ }).click();
    await expect(histView.locator('.diff-panel')).toContainText(
      'Compare #1 (POST 201',
    );
    await expect(histView.locator('.diff-panel')).toContainText('restarted-ok');
    await histView.getByRole('button', { name: 'Close Diff' }).click();

    const respViewer = histView.locator('wtk-http-viewer[mode="response"]');
    await respViewer.getByRole('button', { name: 'Hex' }).click();
    await expect(respViewer).toContainText('Hex Dump');

    // 4. Right-click context menu on row #1 highlights it yellow.
    await histRows.nth(0).click({ button: 'right' });
    await histView.getByRole('button', { name: 'Highlight Yellow' }).click();
    await expect(histRows.nth(0)).toHaveClass(/highlight-yellow/);

    // 5. MCP diff_entries + add_rewrite_rule + list_rewrite_rules.
    const mcpDiff = await callMCP(session.uiURL, 'diff_entries', {
      id_a: 1,
      id_b: 2,
    });
    expect(mcpDiff.isError).toBeFalsy();
    expect(mcpDiff.text).toContain('"StatusA": 201');
    expect(mcpDiff.text).toContain('"StatusB": 200');

    const mcpAddRW = await callMCP(session.uiURL, 'add_rewrite_rule', {
      phase: 'request',
      target: 'header',
      replacement: 'X-Agent-Rewrite: yes',
      comment: 'mcp rule',
    });
    expect(mcpAddRW.isError).toBeFalsy();

    const mcpListRW = await callMCP(session.uiURL, 'list_rewrite_rules', {});
    expect(mcpListRW.isError).toBeFalsy();
    expect(mcpListRW.text).toContain('X-Agent-Rewrite: yes');

    // 6. WebSocket capture through proxy streams live into WebSockets tab.
    const wsServer = http.createServer();
    wsServer.on('upgrade', (_req, socket) => {
      socket.write(
        'HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n',
      );
      socket.once('data', () => {
        socket.write(buildUnmaskedTextFrame('hello-from-ws-server'));
        socket.end();
      });
    });
    await new Promise<void>(resolve =>
      wsServer.listen(0, '127.0.0.1', () => resolve()),
    );
    const wsAddr = wsServer.address() as net.AddressInfo;

    await page.getByRole('tab', { name: 'WebSockets' }).click();

    await new Promise<void>((resolve, reject) => {
      const sock = net.connect(session.proxyPort, '127.0.0.1', () => {
        sock.write(
          `GET http://127.0.0.1:${wsAddr.port}/live HTTP/1.1\r\n` +
            `Host: 127.0.0.1:${wsAddr.port}\r\n` +
            `Upgrade: websocket\r\n` +
            `Connection: Upgrade\r\n` +
            `Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n` +
            `Sec-WebSocket-Version: 13\r\n\r\n`,
        );
      });
      let upgraded = false;
      sock.on('data', chunk => {
        const s = chunk.toString('utf8');
        if (!upgraded && s.includes('101 Switching Protocols')) {
          upgraded = true;
          sock.write(buildMaskedTextFrame('hello-from-ws-client'));
        } else if (upgraded) {
          sock.end();
          resolve();
        }
      });
      sock.on('error', reject);
    });
    await new Promise<void>(resolve => wsServer.close(() => resolve()));

    const wsView = page.locator('wapty-ws-view');
    const wsRows = wsView.locator('wtk-table tbody tr');
    await expect(wsRows).toHaveCount(2);
    await expect(wsView.locator('wtk-table')).toContainText(
      'hello-from-ws-client',
    );
    await expect(wsView.locator('wtk-table')).toContainText(
      'hello-from-ws-server',
    );

    // 7. Live project switching creates an isolated fresh project DB without restarting wapty.
    const switchRes = await fetch(`${session.uiURL}/api/session/switch`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ProjectName: 'engagement-b' }),
    });
    expect(switchRes.ok).toBe(true);
    const switched = (await switchRes.json()) as {
      ProjectName: string;
      CASPKIHash: string;
    };
    expect(switched.ProjectName).toBe('engagement-b');
    expect(switched.CASPKIHash.length).toBeGreaterThan(20);

    await page.reload();
    await expect(page.getByLabel('Active project')).toHaveValue('engagement-b');
    await expect(histRows).toHaveCount(0);

    // 8. wapty browser -dry-run prints Chrome command with proxy & SPKI pin.
    const browserCmd = execFileSync(
      WAPTY_BIN,
      [
        'browser',
        '-ui',
        session.uiURL,
        '-proxy',
        `http://127.0.0.1:${session.proxyPort}`,
        '-dry-run',
      ],
      { encoding: 'utf8' },
    );
    expect(browserCmd).toContain(`--proxy-server=http://127.0.0.1:${session.proxyPort}`);
    expect(browserCmd).toContain(
      `--ignore-certificate-errors-spki-list=${switched.CASPKIHash}`,
    );
  });
});
