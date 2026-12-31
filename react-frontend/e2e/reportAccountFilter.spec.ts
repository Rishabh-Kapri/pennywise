import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('filtering Investing to one asset shows its own transfers', async ({ page }) => {
  const api = await demo(page);
  const name = `Index fund ${Date.now()}`;
  const created = await api.post('accounts', { name, type: 'asset' });
  const fund = (await api.get('accounts')).find((a: { id: string }) => a.id === created.id);
  const transfer = { date: day(0), accountId: api.checking.id, payeeId: fund.transferPayeeId };
  await api.post('transactions', { ...transfer, amount: -4500, note: 'Deposit' });
  await api.post('transactions', { ...transfer, amount: 1200, note: 'Money back' });

  const month = day(0).slice(0, 7);
  const report = (ids: string[]) => api.get(`reports/cashflow?accountIds=${ids.join(',')}`);
  for (const ids of [[], [api.checking.id], [fund.id], [api.checking.id, fund.id]]) {
    const { transfers } = await report(ids);
    const flow = transfers.find((t: { accountId: string }) => t.accountId === fund.id);
    expect(flow, `filter: ${ids}`).toMatchObject({ out: { [month]: 4500 }, in: { [month]: 1200 } });
  }
  const { transfers, income, spending } = await report([fund.id]);
  expect(transfers).toHaveLength(1);
  expect(income.totals[month]).toBe(0);
  expect(spending.totals[month]).toBe(0);

  await page.goto('/reports');
  await page.getByRole('button', { name: 'Investing', exact: true }).click();
  await page.getByRole('button', { name: /^Filters/ }).click();
  await page.getByRole('button', { name: /Select account|Any account/ }).click();
  await page.getByPlaceholder('Search accounts').fill(name);
  await page.getByRole('option', { name }).click();
  await page.keyboard.press('Escape');
  await expect(page.getByText('₹3,300').first()).toBeVisible();
  await expect(page.getByText('No money moved to or from asset accounts')).toHaveCount(0);
  await page.screenshot({ path: 'test-results/investing-one-asset.png' });
});
