import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('a converted purchase, its credit and its instalments count the spending once', async ({ page }) => {
  const api = await demo(page);
  const name = `Phone ${Date.now()}`;
  const payee = await api.post('payees', { name });
  const card = (await api.get('accounts')).find((a: { type: string }) => a.type === 'creditCard');
  const add = async (date: string, amount: number) => {
    const made = await api.post('transactions', { accountId: card.id, payeeId: payee.id, date, amount, note: '' });
    return (Array.isArray(made) ? made[0] : made).id as string;
  };
  const amount = 10000 + (Date.now() % 9000);
  const purchase = await add(day(2, 5), -amount);
  await page.goto(`/transactions/${purchase}`);
  const emi = page.getByRole('region', { name: 'Card EMI' });
  await emi.getByRole('button', { name: 'Converted to EMI' }).click();
  await emi.getByLabel('Months').fill('6');
  await emi.getByLabel('Monthly instalment ₹').fill('3333');
  await emi.getByLabel('First instalment').fill(day(1, 5));
  await emi.getByRole('button', { name: 'Save' }).click();
  await expect(emi.getByText(/The purchase is the spending/)).toBeVisible();

  await add(day(1, 6), -3333);
  await page.reload();
  await expect(emi.getByText(/may be counted twice/)).toBeVisible();
  await add(day(2, 9), amount);
  await page.reload();
  await emi.getByRole('button', { name: 'This is the credit' }).click();
  await expect(emi.getByText(/Each instalment is the spending/)).toBeVisible();
  await emi.getByRole('button', { name: 'Show entries' }).click();
  await expect(emi.getByRole('button', { name: 'Not an instalment' })).toHaveCount(1);
  await page.screenshot({ path: 'test-results/card-emi.png', fullPage: true });

  await page.goto('/settings?section=bills');
  await expect(page.getByRole('region', { name: `${name} EMI` })).toBeVisible();
  await page.screenshot({ path: 'test-results/card-emi-list.png', fullPage: true });
});
