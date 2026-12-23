import { expect, test } from '@playwright/test';
import { day, demo } from './support';

// The demo stack has no AI model, so the reading is a stand-in. Attaching,
// using the suggestion and saving go to the real API.
test('a receipt suggests a split, which is saved only when asked', async ({ page }) => {
  const api = await demo(page);
  const payee = await api.post('payees', { name: `Mart ${Date.now()}` });
  const [food, home] = (await api.get('categories')).filter((c: { isSystem?: boolean; hidden?: boolean }) => !c.isSystem && !c.hidden);
  const saved = await api.post('transactions', {
    accountId: api.checking.id, payeeId: payee.id, categoryId: food.id, date: day(0, new Date().getDate()), amount: -950, note: '',
  });
  const id = saved.id ?? saved[0].id;
  const parts = async () => (await api.get(`transactions/normalized?id=${id}`)).data[0].categoryParts ?? null;

  let view: object = { status: 'none' };
  await page.route(`**/api/transactions/${id}/receipt`, (route) => {
    if (route.request().method() === 'POST') {
      view = {
        status: 'ready',
        suggestion: {
          shop: 'Freshbasket', shared: -50,
          parts: [
            { categoryId: food.id, amount: 665, items: [{ name: 'AASHIRVAAD ATTA 5KG', amount: 289 }, { name: 'SURF EXCEL 2KG', amount: 411 }] },
            { categoryId: home.id, amount: 285, items: [{ name: 'PRESTIGE TAWA', amount: 300 }] },
          ],
        },
      };
      return route.fulfill({ status: 202, json: { status: 'reading' } });
    }
    return route.fulfill({ json: view });
  });

  await page.goto(`/transactions/${id}`);
  const ask = page.getByRole('button', { name: 'Suggest a split' });
  await expect(page.getByText('Receipts & documents')).toBeVisible();
  await expect(ask).toHaveCount(0); // nothing attached yet
  await page.locator('input[type=file]').last().setInputFiles({
    name: 'receipt.png', mimeType: 'image/png',
    buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64'),
  });
  await ask.click();
  await expect(page.getByRole('button', { name: 'Reading the receipt…' })).toBeDisabled();

  const card = page.getByRole('region', { name: 'Split from the receipt' });
  await expect(card.getByText('Freshbasket')).toBeVisible();
  await expect(card.getByText('Includes ₹50 of discounts, shared by price')).toBeVisible();
  await page.screenshot({ path: 'test-results/receipt-split.png' });
  expect(await parts()).toBeNull();

  await card.getByRole('button', { name: 'Use this split' }).click();
  await expect(page.getByLabel(`Amount for ${home.name}`)).toHaveValue('285');
  await expect(card.getByRole('button', { name: 'Use this split' })).toHaveCount(0);
  expect(await parts()).toBeNull();
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect.poll(parts).toEqual([
    { categoryId: food.id, amount: -665 },
    { categoryId: home.id, amount: -285 },
  ]);
});
