import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('choosing who paid keeps the open transaction saveable, with its unsaved note', async ({ page }) => {
  const api = await demo(page);
  const payee = await api.post('payees', { name: `Payer ${Date.now()}` });
  const category = (await api.get('categories')).find((c: { isSystem?: boolean; hidden?: boolean }) => !c.isSystem && !c.hidden);
  const saved = await api.post('transactions', {
    accountId: api.checking.id, payeeId: payee.id, categoryId: category.id, date: day(0, new Date().getDate()), amount: -120, note: '',
  });
  const id = saved.id ?? saved[0].id;
  const stored = async () => (await api.get(`transactions/normalized?id=${id}`)).data[0];

  await page.goto(`/transactions/${id}`);
  const note = page.getByPlaceholder("Anything you'd like to remember about this?");
  await note.fill('for the trip');
  const before = (await stored()).version;
  for (const [step, who] of ['JOINT', 'UNKNOWN'].entries()) {
    await page.getByLabel('Paid by').selectOption(who);
    await expect.poll(async () => (await stored()).version).toBe(before + step + 1);
    await expect(page.getByLabel('Paid by')).toHaveValue(who);
    await expect(note).toHaveValue('for the trip');
  }

  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect.poll(async () => (await stored()).note).toBe('for the trip');
});
