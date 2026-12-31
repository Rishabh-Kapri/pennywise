import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('a purchase refunded the next month stays in both months of Spending', async ({ page }, info) => {
  const api = await demo(page);
  const stamp = String(Date.now()).slice(-6);
  const account = await api.post('accounts', { name: `Refund wallet ${stamp}`, type: 'checking' });
  const payee = await api.post('payees', { name: `Travel desk ${stamp}` });
  const groceries = (await api.get('categories')).find((c: { name: string }) => c.name === 'Groceries');
  for (const [monthsAgo, amount] of [[2, -2500], [1, 2500]]) {
    await api.post('transactions', {
      accountId: account.id, payeeId: payee.id, categoryId: groceries.id, amount, date: day(monthsAgo, 4),
    });
  }
  await page.goto('/reports');
  await page.getByRole('button', { name: 'Spending', exact: true }).click();
  await page.getByRole('button', { name: /^Filters/ }).click();
  await page.getByRole('button', { name: /Select account|Any account/ }).click();
  await page.getByPlaceholder('Search accounts').fill(account.name);
  const answer = page.waitForResponse((r) => r.url().includes('reports/cashflow?') && r.url().includes(account.id));
  await page.getByRole('option', { name: account.name }).click();
  await page.keyboard.press('Escape');
  const { spending } = await (await answer).json();
  console.log('Spending', JSON.stringify(spending));
  await page.waitForTimeout(800); // the chart draws in
  await page.screenshot({ path: info.outputPath('refund.png'), fullPage: true });
  await expect(page.getByText('No spending in the selected period')).toHaveCount(0);
  await expect(page.getByText('Food', { exact: true }).first()).toBeVisible();
});

test('income that cancels out over the period has no share, not NaN%', async ({ page }) => {
  await demo(page);
  // The API refuses money out of Ready to Assign, so older data is made up here.
  await page.route('**/api/reports/cashflow*', async (route) => {
    const response = await route.fetch();
    const report = await response.json();
    const [before, last] = report.months.slice(-2);
    const amounts = { [before]: 5000, [last]: -5000 };
    report.income = { payees: [{ payeeId: '00000000-0000-0000-0000-000000000001', name: 'Old employer', amounts }], totals: amounts };
    await route.fulfill({ response, json: report });
  });
  await page.goto('/reports');
  await page.getByRole('button', { name: 'Income', exact: true }).click();
  const source = page.getByRole('listitem').filter({ hasText: 'Old employer' });
  await expect(source).toContainText('—');
  await expect(page.getByText('NaN')).toHaveCount(0);
});
