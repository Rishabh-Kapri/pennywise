import { expect, test } from '@playwright/test';
import { day, demo } from './support';

const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');

// The demo stack has no job queue or AI model, so reading is a stand-in. The
// setting, the unread count and the documents are real.
test('documents show what was read, and read what was not', async ({ page }) => {
  const api = await demo(page);
  const name = `Mart ${Date.now()}`;
  const payee = await api.post('payees', { name });
  const food = (await api.get('categories')).find((c: { isSystem?: boolean; hidden?: boolean }) => !c.isSystem && !c.hidden);
  const saved = await api.post('transactions', {
    accountId: api.checking.id, payeeId: payee.id, categoryId: food.id, date: day(0, new Date().getDate()), amount: -345, note: '',
  });
  const id = saved.id ?? saved[0].id;
  await page.goto(`/transactions/${id}`);
  await expect(page.getByText('Receipts & documents')).toBeVisible();
  await page.locator('input[type=file]').last().setInputFiles({ name: 'receipt.png', mimeType: 'image/png', buffer: png });
  await expect(page.getByRole('button', { name: 'Suggest a split' })).toBeEnabled(); // no model, so nothing started

  await page.goto('/settings?section=documents');
  const card = page.getByRole('region', { name: 'Read receipts when attached' });
  await expect(card.getByRole('radio', { name: 'On' })).toBeChecked();
  await card.getByRole('radio', { name: 'Off' }).click();
  await expect(card.getByRole('radio', { name: 'Off' })).toBeChecked();
  await page.reload();
  await expect(card.getByRole('radio', { name: 'Off' })).toBeChecked();
  await card.getByRole('radio', { name: 'On' }).click();

  const row = page.getByRole('listitem').filter({ hasText: name });
  await expect(row.getByText('Not read yet')).toBeVisible();
  await expect(card.getByText(/n't been read/)).toBeVisible();

  // A model would answer like this.
  let reading: object = { status: 'none' };
  let unread = 1;
  await page.route('**/api/documents?*', async (route) => {
    const answer = await route.fetch();
    const body = await answer.json();
    for (const doc of body.data) if (doc.transactionId === id) doc.reading = reading;
    return route.fulfill({ response: answer, json: body });
  });
  await page.route('**/api/documents/reading', (route) => {
    if (route.request().method() === 'POST') {
      reading = { status: 'queued' };
      unread = 0;
    }
    return route.fulfill({ json: { enabled: true, canEdit: true, unread } });
  });
  await card.getByRole('button', { name: 'Read it' }).click();
  await expect(row.getByText('Waiting to be read')).toBeVisible();
  await expect(card.getByText(/n't been read/)).toHaveCount(0);
  reading = { status: 'failed', error: 'No AI model is set up for receipts.' };
  await expect(row.getByText('No AI model is set up for receipts.')).toBeVisible({ timeout: 10_000 });

  let asked = 0;
  await page.route(`**/api/transactions/${id}/receipt`, (route) => {
    asked += 1;
    return route.fulfill({ status: 202, json: { status: 'reading' } });
  });
  reading = { status: 'reading' };
  await row.getByRole('button', { name: 'Try again' }).click();
  await expect(row.getByText(/Waiting to be read|Being read/)).toBeVisible();
  await expect(row.getByRole('button', { name: /Read|Try again/ })).toHaveCount(0);
  const items = ['AMUL TAAZA 500ML', 'BINGO TEDHE MEDHE', 'PRINGLES ORIGINAL', 'SURF EXCEL 1KG', 'LED BULB 9W', 'BRITANNIA BREAD', 'TATA SALT 1KG'];
  reading = {
    status: 'ready', shop: 'Freshbasket', date: '2026-12-20', total: 350, problem: 'The receipt is for ₹350, but this payment is ₹345.',
    extras: [{ name: 'Total discount', amount: -40.5, included: true }],
    items: items.map((item, i) => ({ name: item, what: i === 0 ? 'milk' : undefined, amount: 50, category: food.name })),
  };
  await expect(row.getByText('Freshbasket · 20 Dec 2026')).toBeVisible({ timeout: 10_000 });
  await expect(row.getByText(`milk · ${food.name}`)).toBeVisible();
  await expect(row.getByText('TATA SALT 1KG')).toHaveCount(0);
  await page.screenshot({ path: 'test-results/documents.png', fullPage: true });
  await row.getByRole('button', { name: 'Show all 7 items' }).click();
  await expect(row.getByText('TATA SALT 1KG')).toBeVisible();
  await expect(row.getByRole('listitem').filter({ hasText: 'Total discount' })).toContainText(/already in the prices.*-₹40\.50/);
  await row.screenshot({ path: 'test-results/documents-extras.png' });
  await expect(row.getByText('this payment is ₹345')).toBeVisible();
  await row.getByRole('button', { name: 'Read again' }).click();
  expect(asked).toBe(2);

  await page.setViewportSize({ width: 390, height: 844 });
  await expect(row.getByText('Freshbasket · 20 Dec 2026')).toBeVisible({ timeout: 10_000 });
  await page.screenshot({ path: 'test-results/documents-phone.png' });
  await page.getByRole('radio', { name: 'Grid' }).click();
  await expect(row.getByText('Freshbasket')).toHaveCount(0);
});
