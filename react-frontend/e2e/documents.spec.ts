import { expect, test } from '@playwright/test';
import { day, demo, jobUpdates } from './support';

const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');

// The demo stack has no job queue or AI model, so reading is a stand-in. The
// setting, the unread count and the documents are real.
test('documents show what was read, and read what was not', async ({ page }) => {
  const api = await demo(page);
  const jobUpdate = await jobUpdates(page);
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
  await jobUpdate('receipt.read', 'queued');
  await expect(row.getByText('No AI model is set up for receipts.')).toBeVisible({ timeout: 10_000 });

  let asked = 0;
  await page.route(`**/api/transactions/${id}/receipt`, (route) => {
    asked += 1;
    return route.fulfill({ status: 202, json: { status: 'reading' } });
  });
  reading = { status: 'reading' };
  await jobUpdate('receipt.read', 'queued');
  await row.getByRole('button', { name: 'Try again' }).click();
  await expect(row.getByText(/Waiting to be read|Being read/)).toBeVisible();
  await expect(row.getByRole('button', { name: /Read|Try again/ })).toHaveCount(0);
  const items = ['AMUL TAAZA 500ML', 'BINGO TEDHE MEDHE', 'PRINGLES ORIGINAL', 'SURF EXCEL 1KG', 'LED BULB 9W', 'BRITANNIA BREAD', 'TATA SALT 1KG'];
  reading = {
    status: 'ready', shop: 'Freshbasket', date: '2026-12-20', total: 350, problem: 'The receipt is for ₹350, but this payment is ₹345.',
    extras: [{ name: 'Total discount', amount: -40.5, included: true }],
    run: {
      requestedAt: '2026-12-31T02:33:00Z', attempts: 2,
      calls: [
        { purpose: 'receipt_read', provider: 'ollama', model: 'qwen3.5:9b', cloud: false, status: 'error', error: 'out of memory', latencyMs: 9100, startedAt: '2026-12-31T02:33:00Z' },
        { purpose: 'receipt_read', provider: 'ollama', model: 'gemma4:26b', cloud: false, status: 'ok', latencyMs: 27456, inputTokens: 1764, outputTokens: 57, costMicros: 0, startedAt: '2026-12-31T02:33:10Z' },
      ],
    },
    items: items.map((item, i) => ({ name: item, what: i === 0 ? 'milk' : undefined, amount: 50, category: food.name })),
  };
  await jobUpdate('receipt.read', 'succeeded');
  await expect(row.getByText('Freshbasket · 20 Dec 2026')).toBeVisible({ timeout: 10_000 });
  await expect(row.getByText(`milk · ${food.name}`)).toBeVisible();
  await expect(row.getByText('TATA SALT 1KG')).toHaveCount(0);
  await page.screenshot({ path: 'test-results/documents.png', fullPage: true });
  await row.getByRole('button', { name: 'Show all 7 items' }).click();
  await expect(row.getByText('TATA SALT 1KG')).toBeVisible();
  await expect(row.getByRole('listitem').filter({ hasText: 'Total discount' })).toContainText(/already in the prices.*-₹40\.50/);
  await row.screenshot({ path: 'test-results/documents-extras.png' });
  await expect(row.getByText('this payment is ₹345')).toBeVisible();
  await expect(row.getByText('gemma4:26b')).toBeHidden();
  await row.getByText('Technical details').click();
  await expect(row.getByText('gemma4:26b')).toBeVisible();
  await expect(row.getByText('27.5 s · 1,764 tokens in, 57 out')).toBeVisible();
  await expect(row.getByText('Failed: out of memory')).toBeVisible();
  await row.screenshot({ path: 'test-results/documents-run.png' });
  await row.getByRole('button', { name: 'Read again' }).click();
  expect(asked).toBe(2);

  // A cloud model is kept from receipts, so sending it one takes a clear yes.
  reading = { status: 'failed', error: "The receipt couldn't be read." };
  await jobUpdate('receipt.read', 'queued');
  await expect(row.getByText("The receipt couldn't be read.")).toBeVisible({ timeout: 10_000 });
  const aiModel = (slug: string, provider: string) => ({ id: slug, slug, provider, providerId: provider, kind: 'chat', enabled: true, isDefault: false, priority: 1 });
  await page.route('**/api/ai-providers', (route) => route.fulfill({ json: ['ollama', 'openrouter'].map((provider) => ({ id: provider, provider, enabled: true })) }));
  await page.route('**/api/ai-models', (route) => route.fulfill({ json: [aiModel('qwen', 'ollama'), aiModel('haiku', 'openrouter')] }));
  const sent: object[] = [];
  await page.route(`**/api/transactions/${id}/receipt`, (route) => {
    sent.push(route.request().postDataJSON());
    return route.fulfill({ status: 202, json: { status: 'reading' } });
  });
  await row.getByRole('button', { name: 'Use another model' }).click();
  const picker = row.getByRole('form', { name: 'Use another model' });
  await expect(picker.getByRole('button', { name: 'Read with this model' })).toBeDisabled();
  await picker.getByLabel('Model').selectOption('qwen');
  await expect(picker.getByRole('alert')).toHaveCount(0);
  await picker.getByRole('button', { name: 'Read with this model' }).click();
  await expect(picker).toHaveCount(0);
  await expect(row.getByText("The receipt couldn't be read.")).toBeVisible({ timeout: 10_000 });
  await row.getByRole('button', { name: 'Use another model' }).click();
  await picker.getByLabel('Model').selectOption('haiku');
  await expect(picker.getByRole('alert')).toContainText('address');
  await row.screenshot({ path: 'test-results/documents-model.png' });
  await page.setViewportSize({ width: 390, height: 844 });
  await row.screenshot({ path: 'test-results/documents-model-phone.png' });
  await picker.getByRole('button', { name: 'Send it anyway' }).click();
  await expect(picker).toHaveCount(0);
  expect(sent).toEqual([{ modelId: 'qwen' }, { modelId: 'haiku', ignorePrivacy: true }]);

  reading = { status: 'ready', shop: 'Freshbasket', date: '2026-12-20', total: 345, items: [{ name: 'AMUL TAAZA 500ML', amount: 345 }] };
  await jobUpdate('receipt.read', 'queued');
  await expect(row.getByText('Freshbasket · 20 Dec 2026')).toBeVisible({ timeout: 10_000 });
  await page.screenshot({ path: 'test-results/documents-phone.png' });
  await page.getByRole('radio', { name: 'Grid' }).click();
  await expect(row.getByText('Freshbasket')).toHaveCount(0);
});
