import { expect, test } from '@playwright/test';
import { demo, jobUpdates } from './support';

// Reading an email needs a model and a job queue, which the demo stack doesn't
// have, so the waiting receipts are a stand-in. The server's tests match them.
test('a receipt from email waits for its payment and can be attached', async ({ page }) => {
  const api = await demo(page);
  expect(await api.get('emailed-receipts')).toEqual([]);
  const jobUpdate = await jobUpdates(page);
  let waiting: object[] = [];
  const sent: unknown[] = [];
  await page.route(/\/api\/emailed-receipts/, (route) => {
    const request = route.request();
    if (request.method() === 'GET') return route.fulfill({ json: waiting });
    sent.push([request.method(), request.url().split('/api/')[1], request.postDataJSON()]);
    waiting = waiting.slice(1);
    return route.fulfill({ json: {} });
  });
  await page.goto('/settings?section=documents');
  const card = page.getByRole('region', { name: 'Receipts from email' });
  await expect(page.getByRole('region', { name: 'Read receipts when attached' })).toBeVisible();
  await expect(card).toHaveCount(0);

  const payment = (id: string, payee: string, date: string) => ({ id, payee, date, amount: 342, named: false });
  waiting = [
    { id: 'r1', shop: 'Freshbasket', date: '2026-12-31', amount: 342, items: ['Indian Tomato', 'Multi Plug Socket', 'Milk', 'Bread'], payments: [payment('p1', 'Asha Stores', '2026-12-31'), payment('p2', 'Corner Mart', '2026-12-30')] },
    { id: 'r2', shop: 'Lampworks', date: '2026-12-29', amount: 1200, items: ['LED Bulb'], payments: [] },
  ];
  await jobUpdate('receipt.match', 'succeeded');
  await expect(card.getByText('Freshbasket · ₹342')).toBeVisible();
  await expect(card.getByText(/Indian Tomato, Multi Plug Socket and 2 more/)).toBeVisible();
  await expect(card.getByRole('button', { name: 'Attach' })).toHaveCount(1);
  await page.screenshot({ path: 'test-results/emailed-receipts.png' });
  await card.getByLabel('Payment for Freshbasket').selectOption('p2');
  await card.getByRole('button', { name: 'Attach' }).click();
  await expect(card.getByText('Freshbasket · ₹342')).toHaveCount(0);
  await card.getByRole('button', { name: 'Dismiss' }).click();
  await expect(card).toHaveCount(0);
  expect(sent).toEqual([['POST', 'emailed-receipts/r1/attach', { transactionId: 'p2' }], ['DELETE', 'emailed-receipts/r2', null]]);
});
