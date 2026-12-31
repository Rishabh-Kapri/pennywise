import { expect, test } from '@playwright/test';
import { day, demo } from './support';
test.use({ viewport: { width: 1440, height: 1550 } });

test('two partial refunds cannot exceed the purchase price', async ({ page }, info) => {
  const api = await demo(page);
  const name = 'Harbour Books ' + String(Date.now()).slice(-6);
  const payee = await api.post('payees', { name });
  const t = await api.post('transactions', {
    accountId: api.checking.id,
    payeeId: payee.id,
    date: day(1, 5),
    amount: -1000,
    note: '',
  });
  const id = t.id ?? t[0].id;
  await page.goto('/transactions/' + id);
  const back = page.getByRole('region', { name: 'Money back' });
  const add = back.getByRole('button', { name: 'Expect money back' });
  const amount = back.getByLabel('Amount ₹');
  const save = back.getByRole('button', { name: 'Save', exact: true });
  await add.click();
  await amount.fill('700');
  await save.click();
  await expect(back.getByRole('region', { name: name + ' ₹700' })).toBeVisible();

  await add.click();
  await expect(amount).toHaveValue('300');
  await expect(back.getByText('Refund limit: ₹300')).toBeVisible();
  await amount.fill('500');
  await expect(save).toBeDisabled();
  await back.scrollIntoViewIfNeeded();
  await page.screenshot({ path: info.outputPath('refund-limit.png') });
  await amount.fill('300');
  await save.click();
  const second = back.getByRole('region', { name: name + ' ₹300' });
  await second.getByRole('button', { name: /is on its way/ }).click();
  await second.getByRole('button', { name: 'Edit' }).click();
  await expect(save).toBeEnabled();
  await amount.fill('300.01');
  await expect(save).toBeDisabled();

  await second.getByRole('button', { name: 'Cancel' }).click();
  await page.reload();
  await expect(second).toBeVisible({ timeout: 15000 });
  await add.click();
  await expect(back.getByText('Refund limit: ₹0', { exact: true })).toBeVisible();
  await expect(save).toBeDisabled();
  const list = await api.get('expected-payments?transactionId=' + id);
  expect(list.map((e: { amount: number }) => e.amount).sort()).toEqual([300, 700]);
});
