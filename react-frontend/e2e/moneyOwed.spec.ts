import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('a refund is expected, matched once and nets the purchase', async ({ page }) => {
  const api = await demo(page);
  const name = `Shop ${Date.now()}`;
  const payee = await api.post('payees', { name });
  const category = (await api.get('categories')).find((c: { name: string }) => /grocer/i.test(c.name));
  const base = { accountId: api.checking.id, payeeId: payee.id };
  const purchase = await api.post('transactions', { ...base, date: day(1), categoryId: category.id, amount: -2000, note: name });
  await page.goto(`/transactions/${purchase.id ?? purchase[0].id}`);
  const back = page.getByRole('region', { name: 'Money back' });
  await back.getByRole('button', { name: 'Expect money back' }).click();
  await expect(back.getByLabel('Who owes it')).toHaveValue(name);
  await back.getByLabel('Amount ₹').fill('2500');
  await expect(back.getByRole('button', { name: 'Save' })).toBeDisabled();
  await back.getByLabel('Amount ₹').fill('500');
  await back.getByLabel('Due by (optional)').fill(day(1, 2));
  await back.getByRole('button', { name: 'Save' }).click();
  await expect(back.getByText(/overdue/)).toBeVisible();

  await api.post('transactions', { ...base, date: day(0), amount: 500, note: 'Refund' });
  await page.goto('/settings?section=owed');
  const card = page.getByRole('region', { name: `${name} ₹500` });
  await expect(card.getByText('This looks like it:')).toBeVisible();
  await page.screenshot({ path: 'test-results/money-owed.png', fullPage: true });
  await card.getByRole('button', { name: 'This is it' }).click();
  await expect(card).toBeHidden();
  await page.getByRole('button', { name: /finished/ }).click();
  await expect(card.getByText('Received', { exact: true })).toBeVisible();
  const [entry] = (await api.get('expected-payments')).filter((e: { party: string }) => e.party === name);
  expect(entry).toMatchObject({ received: 500, status: 'received', matches: [{ categoryId: category.id }] });
});
