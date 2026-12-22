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
