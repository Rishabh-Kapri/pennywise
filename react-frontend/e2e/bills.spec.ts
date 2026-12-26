import { expect, test } from '@playwright/test';
import { demo } from './support';

// The day here, as the app counts it. In UTC it's still yesterday after midnight in India.
const daysAhead = (n: number) => new Date(Date.now() + n * 86400000).toLocaleDateString('en-CA');

test('a tracked payment waits for the bank entry and is counted once', async ({ page }) => {
  const api = await demo(page);
  // Letters only: bills with alike names and close dates count as one.
  const word = () => Array.from({ length: 10 }, () => String.fromCharCode(97 + Math.floor(Math.random() * 26))).join('');
  const name = word();
  const plumber = word();
  const payee = await api.post('payees', { name });
  await page.goto('/settings?section=recurring');
  await page.getByRole('button', { name: 'New', exact: true }).click();
  await expect(page.getByText('Wait for the payment')).toBeVisible();
  await page.screenshot({ path: 'test-results/recurring-form.png', fullPage: true });
  const rule = await api.post('recurring-transactions', {
    name, accountId: api.checking.id, payeeId: payee.id, amount: -1200, note: '', frequency: 'MONTHLY', intervalCount: 1,
    nextDate: daysAhead(4), mode: 'track', autopay: true, subscription: false,
  });
  expect(rule.mode).toBe('track');
  await page.goto('/settings?section=bills');
  const card = page.getByRole('region', { name: `${name} bill` }).first();
  await expect(card.getByText('Taken automatically in 4 days')).toBeVisible();
  await expect(card.getByText(/waiting for the bill/)).toBeVisible();
  await page.screenshot({ path: 'test-results/bills.png', fullPage: true });

  const balance = async () => (await api.get('accounts')).find((a: { id: string }) => a.id === api.checking.id).balance;
  const before = await balance();
  await api.post('transactions', { accountId: api.checking.id, payeeId: payee.id, date: daysAhead(0), amount: -1260, note: '' });
  expect(await balance()).toBeCloseTo(before - 1260);
  const mine = (await api.get('bills')).filter((b: { party: string }) => b.party === name);
  expect(mine[0]).toMatchObject({ status: 'paid', payment: { amount: -1260 } });
  await page.reload();
  await page.getByRole('button', { name: /settled/ }).click();
  await expect(page.getByRole('region', { name: `${name} bill` }).getByText(/^Paid /)).toBeVisible();

  await page.getByRole('button', { name: 'Add a bill' }).click();
  const form = page.getByRole('region', { name: 'Add a bill' });
  await form.getByLabel('Who to pay').fill(plumber);
  await form.getByLabel('Amount ₹').fill('800');
  await form.getByLabel('Due').fill(daysAhead(-1));
  await form.getByRole('button', { name: 'Save' }).click();
  const manual = page.getByRole('region', { name: `${plumber} bill` });
  await expect(manual.getByText('Payment not seen yet')).toBeVisible();
  await manual.getByRole('button', { name: 'Mark paid' }).click();
  await expect(manual.getByText('Marked paid')).toBeVisible();
});
