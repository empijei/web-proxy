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

test.describe('Wapty MVP 4 — AI Agent Integration (MCP, CLI & Findings)', () => {
  let session: WaptySession;

  test.beforeEach(async () => {
    session = await WaptySession.start();
  });

  test.afterEach(async () => {
    await session.stop();
  });

  test('streams MCP annotations, findings, replays, Repeater tabs, guardrails, and CLI JSON output', async ({
    page,
  }) => {
    await page.goto(session.uiURL);

    // 1. Generate one proxied POST request (ID=1).
    const res1 = await session.sendProxiedRequest({
      method: 'POST',
      path: '/api/widgets?filter=active',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ widget: 'sprocket' }),
    });
    expect(res1.statusCode).toBe(201);

    const historyRows = page.locator('wapty-history-view wtk-table tbody tr');
    await expect(historyRows).toHaveCount(1);

    // 2. MCP get_sitemap sees /api/widgets and query param "filter".
    const sitemap = await callMCP(session.uiURL, 'get_sitemap', {});
    expect(sitemap.isError).toBeFalsy();
    expect(sitemap.text).toContain('/api/widgets');
    expect(sitemap.text).toContain('filter');

    // 3. MCP annotate_entry updates the HTTP History table live via SSE.
    const ann = await callMCP(session.uiURL, 'annotate_entry', {
      round_trip_id: 1,
      tags: ['auth', 'interesting'],
      note: 'AI flagged widget endpoint',
      color: 'yellow',
      agent_name: 'claude',
    });
    expect(ann.isError).toBeFalsy();

    await expect(historyRows.first()).toContainText('AI flagged widget endpoint');
    await expect(historyRows.first()).toHaveClass(/highlight-yellow/);

    // 4. MCP replay_request fails closed when no Target Scope include rules exist yet.
    const scopeBlocked = await callMCP(session.uiURL, 'replay_request', {
      source_round_trip_id: 1,
      body: JSON.stringify({ widget: 'blocked-no-scope' }),
      agent_name: 'claude',
    });
    expect(scopeBlocked.isError).toBe(true);
    expect(scopeBlocked.text).toContain('out of scope');

    // Add 127.0.0.1 to Target Scope via CLI, then replay succeeds and logs under agent:claude.
    execFileSync(
      WAPTY_BIN,
      ['scope', 'add', '-ui', session.uiURL, '-host', '127.0.0.1'],
      { encoding: 'utf8' },
    );
    const replay = await callMCP(session.uiURL, 'replay_request', {
      source_round_trip_id: 1,
      body: JSON.stringify({ widget: 'from-mcp-agent' }),
      agent_name: 'claude',
    });
    expect(replay.isError).toBeFalsy();
    await expect(historyRows).toHaveCount(2);
    await expect(historyRows.nth(1)).toContainText('agent:claude');

    // 5. MCP report_finding updates Findings tab live, and Inspect #1 jumps to History.
    const finding = await callMCP(session.uiURL, 'report_finding', {
      title: 'Missing Auth on Widgets',
      severity: 'high',
      summary: 'Replayed POST succeeded without auth header.',
      evidence_ids: [1, 2],
      agent_name: 'claude',
    });
    expect(finding.isError).toBeFalsy();

    const findingsTab = page.getByRole('tab', { name: 'Findings', exact: true });
    await expect(findingsTab).toHaveText('Findings');
    await findingsTab.click();

    const findingsView = page.locator('wapty-findings-view');
    await expect(findingsView).toContainText('Missing Auth on Widgets');
    await expect(findingsView).toContainText('agent:claude');

    await findingsView.getByRole('button', { name: 'Inspect #1' }).click();
    await expect(
      page.locator('wapty-history-view wtk-http-viewer[mode="request"]'),
    ).toContainText('sprocket');

    // 6. MCP send_to_repeater populates a Repeater tab visible in the UI.
    const toRep = await callMCP(session.uiURL, 'send_to_repeater', {
      source_round_trip_id: 1,
      name: 'Agent Repro',
    });
    expect(toRep.isError).toBeFalsy();

    await page.getByRole('tab', { name: 'Repeater' }).click();
    await expect(
      page.locator('wapty-repeater-view').getByRole('tab', { name: 'Agent Repro' }),
    ).toBeVisible();

    // 7. Toggle off agent active requests in AI / MCP tab -> MCP replay_request is blocked!
    await page.getByRole('tab', { name: 'AI / MCP' }).click();
    await page
      .locator('wapty-ai-view')
      .getByLabel('Allow AI agents to execute active HTTP replay requests')
      .uncheck();
    await expect(page.locator('wapty-ai-view')).toContainText('Saved');

    const blocked = await callMCP(session.uiURL, 'replay_request', {
      source_round_trip_id: 1,
      agent_name: 'claude',
    });
    expect(blocked.isError).toBe(true);
    expect(blocked.text).toContain('disabled');

    // 8. Scriptable CLI subcommands return valid JSON over sRPC.
    const histOut = execFileSync(
      WAPTY_BIN,
      ['history', 'search', '-ui', session.uiURL, '--json'],
      { encoding: 'utf8' },
    );
    const histParsed = JSON.parse(histOut) as { Entries: Array<{ ID: number }> };
    expect(histParsed.Entries.length).toBe(2);

    const findOut = execFileSync(
      WAPTY_BIN,
      ['findings', 'list', '-ui', session.uiURL, '--json'],
      { encoding: 'utf8' },
    );
    const findParsed = JSON.parse(findOut) as {
      Findings: Array<{ Title: string }>;
    };
    expect(findParsed.Findings[0].Title).toBe('Missing Auth on Widgets');
  });
});
