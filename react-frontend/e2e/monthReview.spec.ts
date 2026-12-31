import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('month review shows a refund as money back, not as spending', async ({ page }, info) => {
  const api = await demo(page);
  const stamp = String(Date.now()).slice(-6);
  const { categoryGroupId } = (await api.get('categories')).find((c: { name: string }) => c.name === 'Groceries');
  const category = await api.post('categories', { name: `Shop returns ${stamp}`, categoryGroupId });
  const account = await api.post('accounts', {
    type: 'checking', name: `Travel cash ${stamp}`, budgetStartDate: day(1, 1), budgetOpeningBalance: 1000,
  });
  const payee = await api.post('payees', { name: `Corner shop ${stamp}` });
  for (const [amount, on] of [[550, 5], [-100, 16]]) {
    await api.post('transactions', {
      accountId: account.id, payeeId: payee.id, categoryId: category.id, amount, date: day(1, on),
    });
  }
  const review = await api.get(`planning/months/${day(1).slice(0, 7)}`);
  console.log('GET month', JSON.stringify(review.lines.find((l: { id: string }) => l.id === category.id)));

  await page.goto('/plan?tab=month');
  const line = page.locator('button[aria-expanded]').filter({ hasText: category.name });
  await line.click();
  const detail = line.locator('..').getByRole('listitem').filter({ hasText: payee.name });
  await expect(detail).toHaveCount(2);
  console.log('Rendered', JSON.stringify(await line.locator('..').innerText()));
  await line.evaluate((el) => el.scrollIntoView({ block: 'center' }));
  await page.screenshot({ path: info.outputPath('credit.png') });
  await expect(line).toContainText('−₹450 of ₹0');
  await expect(line).toContainText('₹450 under plan');
  await expect(detail.filter({ hasText: '−₹550' })).toHaveCount(1);
  await expect(detail.filter({ hasText: '₹100' })).not.toContainText('−');
});
