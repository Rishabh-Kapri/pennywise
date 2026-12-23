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
  await save.click();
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
  await save.click();
  await expect(row).toContainText(new RegExp(`${first.name}\\s\\+ 2 more`));
  expect((await parts()).map((p: { amount: number }) => p.amount)).toEqual([-4200, -1500, -500]);

  // The category cell opens the panel, where the split comes off again.
  await row.getByText('+ 2 more').click();
  await split.getByRole('button', { name: 'Remove split' }).click();
  await save.click();
  await expect(row.getByText(first.name, { exact: true })).toBeVisible();
  expect(await parts()).toBeUndefined();
});
