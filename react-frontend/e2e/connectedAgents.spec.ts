import { expect, test } from '@playwright/test';
import { demo } from './support';

// Connect an agent the way a person does, then use its key as the agent would.
test('connect an agent, ask it for totals, change what it sees and disconnect it', async ({ page }) => {
  const api = await demo(page);
  const name = `Claude ${Date.now()}`;
  await page.goto('/settings?section=agents');
  await page.getByLabel('Name', { exact: true }).fill(name);
  await expect(page.getByRole('radio', { name: 'Redacted' })).toBeChecked();
  if (process.env.E2E_SHOTS) await page.screenshot({ path: `${process.env.E2E_SHOTS}/agents-form.png` });
  await page.getByRole('button', { name: 'Connect', exact: true }).click();

  const done = page.getByRole('region', { name: 'Finish connecting' });
  const command = await done.locator('pre').first().innerText();
  const [, url] = command.match(/pennywise (\S+) --header/) ?? [];
  const [, key] = command.match(/Bearer (pwa_v1_[\w-]+)/) ?? [];
  expect(url).toMatch(/\/api\/mcp$/);
  if (process.env.E2E_SHOTS) await page.screenshot({ path: `${process.env.E2E_SHOTS}/agents-key.png` });

  const send = (method: string, params: object) =>
    page.request.post(url, {
      headers: { Authorization: `Bearer ${key}`, Accept: 'application/json, text/event-stream' },
      data: { jsonrpc: '2.0', id: 1, method, params },
    });
  const ask = async (name: string, input: object) => {
    const answer = await send('tools/call', { name, arguments: input });
    expect(answer.ok(), await answer.text()).toBeTruthy();
    const { result } = await answer.json();
    return { failed: !!result.isError, text: result.content[0].text as string };
  };

  const month = new Date().toLocaleDateString('en-CA').slice(0, 7);
  const report = await api.get(`reports/cashflow?startMonth=${month}&endMonth=${month}`);
  const spent = await ask('summarize_money', { start_date: `${month}-01`, end_date: lastDay(month) });
  expect(JSON.parse(spent.text).result.total).toBeCloseTo(report.spending.totals[month] ?? 0, 2);

  const list = await ask('list_transactions', { limit: 100 });
  expect(list.text).not.toContain('HDFC Checking');
  expect(JSON.parse(list.text).result.transactions.length).toBeGreaterThan(0);

  await done.getByRole('button', { name: 'Done' }).click();
  const row = page.getByRole('list', { name: 'Connected agents' }).getByRole('listitem').filter({ hasText: name });
  await expect(row).toContainText('Read only');
  await row.getByLabel(`What ${name} can see`).selectOption('totals');
  await expect.poll(async () => (await ask('list_transactions', {})).failed).toBe(true);
  if (process.env.E2E_SHOTS) await page.screenshot({ path: `${process.env.E2E_SHOTS}/agents-list.png` });

  await row.getByRole('button', { name: 'Disconnect' }).click();
  await row.getByRole('button', { name: 'Disconnect for good' }).click();
  await expect(row).toHaveCount(0);
  expect((await send('tools/list', {})).status()).toBe(401);

  // The two kinds of key don't open each other's door.
  expect((await page.request.get('/api/accounts', { headers: { 'X-API-Key': key } })).status()).toBe(401);
});

function lastDay(month: string) {
  const [year, m] = month.split('-').map(Number);
  return new Date(Date.UTC(year, m, 0)).toISOString().slice(0, 10);
}
