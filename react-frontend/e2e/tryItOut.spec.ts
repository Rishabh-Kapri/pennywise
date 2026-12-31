import { expect, test, type Page } from '@playwright/test';
import { demo } from './support';

// The demo has no AI models, so the steps are stand-ins in the shape cipher sends.
const lines = (steps: object[]) => steps.map((step) => JSON.stringify(step)).join('\n') + '\n';

async function open(page: Page, answer: (body: Record<string, unknown>) => object[]) {
  const api = await demo(page);
  const asked: Record<string, unknown>[] = [];
  const model = (id: string, kind: string, slug: string) => ({ id, providerId: 'p1', provider: 'ollama', kind, slug, isDefault: false, enabled: true, priority: 1 });
  await page.route('**/api/ai-providers', (route) => route.fulfill({ json: [{ id: 'p1', provider: 'ollama', enabled: true }] }));
  await page.route('**/api/ai-models', (route) =>
    route.fulfill({ json: [model('m-chat', 'chat', 'gemma-home'), model('m-check', 'decision', 'jev'), model('m-embed', 'embedding', 'bge-m3')] }));
  await page.route('**/api/memory', (route) => route.fulfill({ json: [] }));
  await page.route('**/api/memory/try', (route) => {
    const body = route.request().postDataJSON();
    asked.push(body);
    return route.fulfill({ contentType: 'application/x-ndjson', body: `\n${lines(answer(body))}` });
  });
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.setViewportSize({ width: 1280, height: 1400 });
  await page.goto('/settings?section=memory');
  await page.getByRole('radio', { name: 'Try it out' }).click();
  return { api, asked };
}

const call = (model: string, message: string, reply: string, cloud = false) => ({
  provider: cloud ? 'typesafe' : 'ollama', model, cloud, filter: cloud ? 'redacted' : 'exact', latencyMs: 420, inputTokens: 310, outputTokens: 24,
  parts: [{ role: 'instructions', text: 'Read this message.' }, { role: 'message', text: message }], reply,
});

test('a made-up bank message shows what every step did, and the models picked', async ({ page }) => {
  const steps = (body: Record<string, unknown>) => [
    { step: 'check', state: 'running' },
    { step: 'check', state: 'done', ms: 420, output: { messageType: 'transaction', isTransaction: true, type: 'debit', confidence: 0.97 }, calls: [call('jev', 'INR 842.00 was debited for a payment to [name 1]', '{"isTransaction": 0.97}', true)] },
    { step: 'extract', state: 'done', ms: 2100, output: { account: '4523', merchant: 'CORNER BISTRO', amount: 842, timestamp: '2026-12-23T00:00:00Z' }, calls: [call('gemma-home', 'INR 842.00 was debited', '{"amount": 842}')] },
    { step: 'verify', state: 'done', ms: 390, output: { valid: true, confidence: 0.95, channel: 'CARD' } },
    { step: 'lookup', state: 'done', ms: 4, output: { names: [{ name: 'CARD | CORNER BISTRO', known: true, past: [
      { payee: 'Corner Bistro', category: 'Dining Out', date: '2026-12-01', amount: 640 }, { payee: 'Corner Bistro', category: 'Entertainment', date: '2026-11-12', amount: 2100, applies: 'once' }] }] } },
    { step: 'predict', state: 'done', ms: 3200, output: { payeeName: 'Corner Bistro', categoryName: body.models && Object.keys(body.models).length ? 'Dining Out' : 'Groceries', confidence: 0.75, reasoning: 'A restaurant.' } },
    { step: 'end', state: 'done', output: { next: 'transaction.create', verdict: { isTransaction: true, type: 'debit' }, entities: { amount: 842, date: '2026-12-23T00:00:00Z', merchant: 'CORNER BISTRO' },
      prediction: { payeeName: 'Corner Bistro', categoryName: body.models && Object.keys(body.models).length ? 'Dining Out' : 'Groceries', confidence: 0.75, source: 'predictor' } } },
  ];
  const { asked } = await open(page, steps);
  const form = page.getByRole('form', { name: 'Try it out' });
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(form.getByRole('alert')).toHaveText('Paste a bank message first.');

  const text = 'INR 842.00 was debited from account ending 4523 for a payment to CORNER BISTRO on 23-12-26.';
  await form.getByLabel('Message', { exact: true }).fill(text);
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.getByText('₹842 to Corner Bistro would be added in Groceries, waiting for your approval.')).toBeVisible();
  await expect(page.getByText('Nothing was saved or learned.')).toBeVisible();

  // Only models that can run a step are offered for it.
  await expect(form.getByLabel('Is it a payment?').getByRole('option')).toHaveText(['Your usual model', 'gemma-home', 'jev']);
  await expect(form.getByLabel('Choose a category').getByRole('option')).toHaveText(['Your usual model', 'gemma-home']);
  await form.getByLabel('Choose a category').selectOption('gemma-home');
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.getByText('₹842 to Corner Bistro would be added in Dining Out, waiting for your approval.')).toBeVisible();
  await expect(page.locator('details')).toHaveCount(2);
  expect(asked).toEqual([
    { kind: 'message', models: {}, source: 'sms', text },
    { kind: 'message', models: { predict: 'm-chat' }, source: 'sms', text },
  ]);

  const latest = page.locator('details').first();
  const memory = latest.getByRole('listitem', { name: 'Ask memory' });
  await expect(memory).toContainText("Known, but the choices don't settle it");
  await expect(memory).toContainText('just this once');
  const check = latest.getByRole('listitem', { name: 'Is it a payment?' });
  await check.getByRole('button', { name: /What jev saw and said/ }).click();
  await expect(check.locator('mark')).toHaveText('[name 1]');
  await page.screenshot({ path: 'test-results/try-message.png', fullPage: true });
  await page.setViewportSize({ width: 390, height: 1400 });
  await page.screenshot({ path: 'test-results/try-message-phone.png' });
});

test('a receipt shows what each item was compared with', async ({ page }) => {
  let categories: { id: string; name: string }[] = [];
  const alike = [{ layer: 'feedback', text: 'lamp', category: 'Home', verdict: 'corrected', score: 0.81, byMeaning: true }, { layer: 'feedback', text: 'treadmill', category: 'Health', verdict: 'stated', score: 0.22, byMeaning: true }];
  const { api, asked } = await open(page, () => {
    const [home] = categories;
    const item = { name: 'TBL LAMP LED', what: 'table lamp', amount: 499 };
    return [
      { step: 'categorize', state: 'done', ms: 1800, output: { total: 499, items: [item] } },
      { step: 'remember', state: 'done', ms: 60, output: [{ item: 'table lamp', vector: { text: 'table lamp', model: 'bge-m3', size: 1024, numbers: [0.012, -0.044] }, alike }] },
      { step: 'again', state: 'done', ms: 900, output: [{ item: 'table lamp', categoryId: home.id, like: 'lamp' }] },
      { step: 'end', state: 'done', output: { receipt: { total: 499, items: [{ ...item, categoryId: home.id }] }, split: { parts: [{ categoryId: home.id, amount: 499 }] } } },
    ];
  });
  categories = (await api.get('categories')).filter((c: { isSystem?: boolean; hidden?: boolean }) => !c.isSystem && !c.hidden);
  await page.getByRole('radio', { name: 'Receipt' }).click();
  const form = page.getByRole('form', { name: 'Try it out' });
  await form.getByLabel('Items', { exact: true }).fill('TBL LAMP LED');
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(form.getByRole('alert')).toHaveText('Add a price at the end of “TBL LAMP LED”.');
  await form.getByLabel('Items', { exact: true }).fill('TBL LAMP LED ₹499');
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.getByText(`Suggested split: ${categories[0].name} ₹499.`)).toBeVisible();
  expect(asked[0]).toMatchObject({ kind: 'receipt', items: [{ name: 'TBL LAMP LED', amount: 499 }] });
  await page.getByRole('button', { name: /table lamp closest: lamp, 0.81/ }).click();
  await expect(page.getByText('became 1,024 numbers with bge-m3')).toBeVisible();
  await expect(page.getByText('Moved to Home')).toBeVisible();
  await page.screenshot({ path: 'test-results/try-receipt.png', fullPage: true });
});

test('words show how close they are to what is remembered, and a failure is said', async ({ page }) => {
  await open(page, (body) =>
    body.models && Object.keys(body.models).length
      ? [{ step: 'embed', state: 'failed', ms: 20, output: { text: 'desk lamp' }, error: "Your AI server isn't answering." }]
      : [
          { step: 'embed', state: 'done', ms: 35, output: { text: 'desk lamp', model: 'bge-m3', size: 1024, numbers: [0.012, -0.044] } },
          { step: 'alike', state: 'done', ms: 3, output: [{ layer: 'episodes', text: 'Lights & Co: table lamp', score: 0.79, byMeaning: true }, { layer: 'feedback', text: 'lamp', category: 'Home', verdict: 'accepted', score: 0.4, byMeaning: false }] },
        ]);
  await page.getByRole('radio', { name: 'Words' }).click();
  const form = page.getByRole('form', { name: 'Try it out' });
  await form.getByRole('textbox', { name: 'Words' }).fill('desk lamp');
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.getByText('A purchase of yours')).toBeVisible();
  await expect(page.getByText(/only their spelling was compared/)).toBeVisible();
  await page.screenshot({ path: 'test-results/try-words.png', fullPage: true });
  await form.getByLabel('Compare meanings').selectOption('bge-m3');
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.getByRole('alert')).toHaveText("Your AI server isn't answering.");
});
