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
  await expect(back.getByText(/days late/)).toBeVisible();
  await expect(back.getByText(/Worth checking with/)).toBeVisible();
  await back.getByRole('button', { name: 'Wait another week' }).click();
  await expect(back.getByText(/Checking the money that comes in until/)).toBeVisible();

  // Part of it is asked about once, and "not this one" is remembered.
  await api.post('transactions', { ...base, date: day(0), amount: 450, note: 'Something else' });
  await page.reload();
  await expect(back.getByText(/₹450 from .* Is it part of this\?/)).toBeVisible();
  await back.getByRole('button', { name: 'Not this one' }).click();
  await expect(back.getByText('You won’t be asked about that payment again.')).toBeVisible();
  await back.getByRole('button', { name: 'Undo' }).click();
  await expect(back.getByText(/Is it part of this\?/)).toBeVisible();
  await back.getByRole('button', { name: 'Not this one' }).click();
  await expect(back.getByRole('button', { name: 'Undo' })).toBeVisible();

  await api.post('transactions', { ...base, date: day(0), amount: 500, note: 'Refund' });
  await page.goto('/settings?section=owed');
  const card = page.getByRole('region', { name: `${name} ₹500` });
  await expect(card.getByText(/₹500 from .* Is this it\?/)).toBeVisible();
  expect((await api.get('alerts')).map((a: { title: string }) => a.title)).toContain(`Refund from ${name} may be here`);
  await page.screenshot({ path: 'test-results/money-owed.png', fullPage: true });
  const entryNow = async () => (await api.get('expected-payments')).find((e: { party: string }) => e.party === name);
  await card.getByRole('button', { name: 'This is it' }).click();
  await expect(card.getByText(`Refund from ${name} received`)).toBeVisible();
  await expect(card.getByText(`₹500 went back into ${category.name}.`)).toBeVisible();
  await page.screenshot({ path: 'test-results/money-owed-received.png', fullPage: true });

  // Undo asks again, and gives the credit its own category back.
  await card.getByRole('button', { name: 'Undo' }).click();
  await expect(card.getByText(/Is this it\?/)).toBeVisible();
  const undone = await entryNow();
  expect(undone).toMatchObject({ received: 0, matches: [] });
  expect(undone.suggestion.categoryId).not.toBe(category.id);
  await card.getByRole('button', { name: 'This is it' }).click();
  await expect(card.getByText(`Refund from ${name} received`)).toBeVisible();

  await page.reload();
  await expect(card).toBeHidden();
  await page.getByRole('button', { name: /finished/ }).click();
  await expect(card.getByText(`Refund from ${name} received`)).toBeVisible();
  expect(await entryNow()).toMatchObject({ received: 500, status: 'received', matches: [{ categoryId: category.id }] });
});
