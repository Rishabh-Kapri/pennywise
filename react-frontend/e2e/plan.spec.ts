import { expect, test } from '@playwright/test';
import { day, demo } from './support';

const word = () => Array.from({ length: 10 }, () => String.fromCharCode(97 + Math.floor(Math.random() * 26))).join('');

test('last month’s overspending can be covered or left to carry over', async ({ page }) => {
  const api = await demo(page);
  const name = word();
  const group = (await api.get('category-groups')).find((g: { isSystem: boolean }) => !g.isSystem);
  await api.post('categories', { name, categoryGroupId: group.id });
  const category = (await api.get('categories')).find((c: { name: string }) => c.name === name);
  const payee = await api.post('payees', { name });
  await api.post('transactions', { accountId: api.checking.id, payeeId: payee.id, date: day(1, 12), amount: -700, categoryId: category.id, note: '' });
  await page.goto('/plan?tab=month');
  const row = page.getByRole('region', { name: 'Overspent categories' }).getByRole('listitem').filter({ hasText: name });
  await expect(row).toBeVisible();
  await page.screenshot({ path: 'test-results/month-review.png', fullPage: true });
  await row.getByRole('button', { name: 'Cover' }).click();
  await expect(row).toBeHidden();
  const line = page.getByRole('button', { name: new RegExp(name) });
  await line.click();
  await expect(page.getByText(/Moved from|Assigned/).first()).toBeVisible();
  await page.screenshot({ path: 'test-results/month-detail.png', fullPage: true });
});

test('an account that runs short before payday is flagged with the reason', async ({ page }) => {
  const api = await demo(page);
  const name = word();
  await page.goto('/plan');
  await page.getByRole('button', { name: 'Add a one-off payment' }).click();
  await page.getByLabel('What for').fill(name);
  await page.getByLabel('Amount ₹').fill('9000000');
  await page.getByLabel('When').fill(new Date(Date.now() + 5 * 86400000).toISOString().slice(0, 10));
  await page.getByLabel('Paid from').selectOption(api.checking.id);
  const balance = (await api.get('accounts')).find((a: { id: string }) => a.id === api.checking.id).balance;
  await page.getByRole('button', { name: 'Add', exact: true }).click();
  const short = page.getByRole('region', { name: 'Accounts that run short' }).getByRole('listitem').filter({ hasText: api.checking.name }).first();
  await expect(short).toContainText(/short/);
  await short.getByRole('button', { name: 'What takes it there' }).click();
  await expect(short.getByText(name)).toBeVisible();
  await page.setViewportSize({ width: 1100, height: 2200 });
  await page.screenshot({ path: 'test-results/forecast.png', fullPage: true });
  // Planning it moved no money.
  expect((await api.get('accounts')).find((a: { id: string }) => a.id === api.checking.id).balance).toBe(balance);
  await page.getByRole('button', { name: `Remove ${name}` }).click();
  await expect(page.getByText(name)).toHaveCount(0);
});
