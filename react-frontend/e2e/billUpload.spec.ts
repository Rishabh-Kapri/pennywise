import { expect, test } from '@playwright/test';
import { demo, jobUpdates } from './support';

const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');

// The demo stack has no AI model or job queue, so /api/receipts is a stand-in
// here. The server's own tests cover what it does.
test('a bill is uploaded, finished, and can be taken off a payment', async ({ page }) => {
  const api = await demo(page);
  const food = (await api.get('categories')).find((c: { isSystem?: boolean; hidden?: boolean }) => !c.isSystem && !c.hidden);
  const bill = { id: 'b1', accountId: api.checking.id, mimeType: 'image/png', createdAt: new Date().toISOString() };
  const payment = { id: 'p1', payee: 'Freshbasket', date: '2026-12-10', amount: 950, hasDocuments: false };

  let bills: object[] = [];
  let looks = 0;
  const sent: { path: string; body: string }[] = [];
  await page.route(/\/api\/receipts(\/|$)/, (route) => {
    const request = route.request();
    const path = `${request.method()} ${new URL(request.url()).pathname.replace('/api/receipts', '')}`;
    if (path === 'GET ') {
      looks++;
      return route.fulfill({ json: bills });
    }
    if (path.endsWith('/file')) return route.fulfill({ contentType: 'image/png', body: png });
    sent.push({ path, body: request.postData() ?? '' });
    if (path === 'POST ') bills = [{ ...bill, status: 'reading' }];
    if (path === 'POST /b1/finish') bills = [{ ...bill, status: 'matched', transaction: payment }];
    if (path === 'POST /b1/separate') bills = [{ ...bill, status: 'added', transaction: { ...payment, id: 'p2' } }];
    if (path === 'DELETE /b1') bills = [];
    return route.fulfill({ status: 200, json: bills[0] ?? {} });
  });

  const jobUpdate = await jobUpdates(page);
  await page.clock.install();
  await page.goto('/transactions');
  await page.getByRole('button', { name: 'Upload bill' }).click();
  const upload = page.getByRole('button', { name: 'Upload', exact: true });
  await expect(upload).toBeDisabled();
  await page.locator('input[type=file][aria-label=Bill]').setInputFiles([
    { name: 'front.png', mimeType: 'image/png', buffer: png },
    { name: 'back.png', mimeType: 'image/png', buffer: png },
  ]);
  await page.getByLabel('Paid from').selectOption({ label: api.checking.name });
  await page.screenshot({ path: 'test-results/bill-upload.png' });
  await upload.click();
  await expect(page.getByText('Reading a bill…')).toBeVisible();
  expect(sent[0].body).toContain('front.png');
  expect(sent[0].body).toContain('back.png');
  expect(sent[0].body).toContain(api.checking.id);

  // Nothing asks while it is read; the job's update brings the result.
  await page.waitForLoadState('networkidle');
  const before = looks;
  await page.clock.runFor(60_000);
  expect(looks).toBe(before);
  bills = [{ ...bill, status: 'waiting', problem: "Pennywise couldn't read the date.", draft: { shop: 'Freshbasket', date: '', amount: 950, categoryId: null }, payments: [payment] }];
  await jobUpdate('receipt.save', 'succeeded');
  await expect(page.getByText("Pennywise couldn't read the date.")).toBeVisible();
  await page.getByRole('button', { name: 'Finish' }).click();
  const form = page.getByRole('group', { name: 'Finish this bill' });
  await expect(form.getByLabel('Paid to')).toHaveValue('Freshbasket');
  await form.getByRole('button', { name: 'Add transaction' }).click();
  await expect(page.getByText('Choose the date you paid.')).toBeVisible();
  await form.getByLabel('Date').fill('2026-12-10');
  await form.getByLabel('Category').selectOption(food.id);
  await page.screenshot({ path: 'test-results/bill-finish.png' });
  await form.getByRole('button', { name: 'Attach here' }).click();
  await expect(page.getByText('Attached to Freshbasket, ₹950')).toBeVisible();
  expect(JSON.parse(sent[1].body)).toEqual({ transactionId: 'p1' });

  await page.getByRole('button', { name: 'Not this payment' }).click();
  await expect(page.getByText('Added Freshbasket, ₹950')).toBeVisible();
  await page.getByRole('button', { name: /^Clear/ }).click();
  await expect(page.getByRole('list', { name: 'Bills' })).toHaveCount(0);
});
