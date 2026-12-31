import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('a payment is split over categories, counted by part and joined again', async ({ page }) => {
  const api = await demo(page);
  const name = `Bazaar ${Date.now()}`;
  const payee = await api.post('payees', { name });
  const [first, second, third] = (await api.get('categories')).filter((c: { isSystem?: boolean; hidden?: boolean }) => !c.isSystem && !c.hidden);
  const saved = await api.post('transactions', {
    accountId: api.checking.id, payeeId: payee.id, categoryId: first.id, date: day(0, new Date().getDate()), amount: -6000, note: name,
  });
  const id = saved.id ?? saved[0].id;
  const parts = async () => (await api.get(`transactions/normalized?id=${id}`)).data[0].categoryParts;
  const save = page.getByRole('button', { name: 'Save', exact: true });
  // The row updates optimistically. Read the stored parts only after the PATCH.
  const saveAndWait = async () => {
    const saved = page.waitForResponse((r) => r.request().method() === 'PATCH' && r.url().endsWith(`/api/transactions/${id}`));
    await save.click();
    expect((await saved).ok()).toBeTruthy();
  };
  const split = page.getByRole('group', { name: 'Split over categories' });
  const row = page.getByTestId(`transaction-${id}`);
  const pick = async (index: number, category: string) => {
    await split.getByRole('listitem').nth(index).getByRole('button').first().click();
    await page.getByLabel('Search categories').fill(category);
    await page.getByRole('option', { name: category }).last().click();
  };

  await page.goto(`/transactions/${id}`);
  await page.getByRole('button', { name: 'Split', exact: true }).click();
  await expect(split.getByText('Choose a category for each part')).toBeVisible();
  await save.click();
  await expect(page.getByText('Finish the split first')).toBeVisible();
  await split.getByLabel(`Amount for ${first.name}`).fill('4000+200');
  await expect(split.getByLabel('Amount for part 2')).toHaveValue('1,800');
  await pick(1, second.name);
  await page.screenshot({ path: 'test-results/split-editor.png' });
  await saveAndWait();
  await expect(row).toContainText(new RegExp(`${first.name}\\s\\+ 1 more`));
  expect(await parts()).toEqual([
    { categoryId: first.id, amount: -4200 },
    { categoryId: second.id, amount: -1800 },
  ]);

  // Only its share counts under one of its categories.
  const filtered = await api.get(`transactions/normalized?categoryId[]=${second.id}&note=${encodeURIComponent(name)}`);
  expect(filtered.data).toHaveLength(1);
  await page.getByRole('button', { name: /^Filters/ }).click();
  await page.getByRole('button', { name: 'Any category' }).click();
  await page.getByLabel('Search categories').fill(second.name);
  await page.getByRole('option', { name: second.name }).click();
  await expect(row.getByText('of ₹6,000')).toBeVisible();
  await expect(row.getByText('-₹1,800')).toBeVisible();
  await page.keyboard.press('Escape');
  await page.screenshot({ path: 'test-results/split-share.png' });

  // A new amount waits for the parts; a third part takes from the one before it.
  await page.goto(`/transactions/${id}`);
  await page.getByLabel('Amount spent').fill('6200');
  await expect(split.getByText('₹200 still needs a category')).toBeVisible();
  await split.getByRole('button', { name: 'Add category' }).click();
  await pick(2, third.name);
  await split.getByLabel(`Amount for ${third.name}`).fill('500');
  await expect(split.getByLabel(`Amount for ${second.name}`)).toHaveValue('1,500');
  await saveAndWait();
  await expect(row).toContainText(new RegExp(`${first.name}\\s\\+ 2 more`));
  expect((await parts()).map((p: { amount: number }) => p.amount)).toEqual([-4200, -1500, -500]);

  // The category cell opens the panel, where the split comes off again.
  await row.getByText('+ 2 more').click();
  await split.getByRole('button', { name: 'Remove split' }).click();
  await saveAndWait();
  await expect(row.getByText(first.name, { exact: true })).toBeVisible();
  expect(await parts()).toBeUndefined();
});

test('money back for a split purchase goes to the part it was for', async ({ page }) => {
  const api = await demo(page);
  const name = `Depot ${Date.now()}`;
  const payee = await api.post('payees', { name });
  const card = (await api.get('accounts')).find((a: { type: string }) => a.type === 'creditCard');
  const [first, second] = (await api.get('categories')).filter((c: { isSystem?: boolean; hidden?: boolean }) => !c.isSystem && !c.hidden);
  const total = 20000 + (Date.now() % 9000);
  const add = async (amount: number, more = {}) => {
    const made = await api.post('transactions', { accountId: card.id, payeeId: payee.id, date: day(1, amount < 0 ? 3 : 5), amount, note: '', ...more });
    return (made.id ?? made[0].id) as string;
  };
  const purchase = await add(-total, {
    categoryId: first.id,
    categoryParts: [
      { categoryId: first.id, amount: 5000 - total },
      { categoryId: second.id, amount: -5000 },
    ],
  });
  const read = async (id: string) => (await api.get(`transactions/normalized?id=${id}`)).data[0];
  await api.post('expected-payments', { kind: 'refund', party: name, amount: 9200, dueDate: null, note: '', transactionId: purchase });

  // 4,600 fits no part, so it asks; 5,000 is exactly one of them.
  const some = await add(4600);
  await page.goto(`/transactions/${purchase}`);
  const back = page.getByRole('region', { name: 'Money back' });
  await back.getByLabel('Put it back in').selectOption(second.name);
  await back.screenshot({ path: 'test-results/split-refund.png' });
  await back.getByRole('button', { name: 'This is it' }).click();
  await expect(back.getByLabel('Put it back in')).toBeHidden();
  expect(await read(some)).toMatchObject({ categoryId: second.id });
  const rest = await add(5000);
  await page.reload();
  await expect(back.getByLabel(`Put it back in ${second.name}`)).toBeChecked();
  await back.getByRole('button', { name: 'This is it' }).click();
  await expect(back.getByText(`Refund from ${name} received`)).toBeVisible();
  expect(await read(rest)).toMatchObject({ categoryId: second.id });

  // The credit for a conversion to EMI cancels every part, paise included.
  await api.put('emi-plans', { purchaseId: purchase, months: 6, instalment: 4000, firstDate: day(0, 5) });
  const credit = await add(total - 0.4);
  await page.reload();
  const emi = page.getByRole('region', { name: 'Card EMI' });
  await expect(emi.getByLabel('Split it like the purchase, so the two cancel out')).toBeChecked();
  await emi.getByRole('button', { name: 'This is the credit' }).click();
  await expect(emi.getByText(/The credit cancels the purchase/)).toBeVisible();
  expect((await read(credit)).categoryParts.map((p: { amount: number }) => p.amount)).toEqual([total - 5000.4, 5000]);
});
