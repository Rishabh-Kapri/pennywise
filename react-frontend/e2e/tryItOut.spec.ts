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
    { step: 'predict', state: 'done', ms: 3200, output: { payeeName: 'Corner Bistro', categoryName: body.models && Object.keys(body.models).length ? 'Dining Out' : 'Groceries', confidence: 0.75, reasoning: 'A restaurant.',
      people: { from: 421, to: 1263, months: 6, groups: [{ payee: 'Tailor', category: 'Wedding', payments: 4, sameTime: 2 }, { payee: 'Cabs', category: 'Travel', payments: 1 }] } } },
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
    { kind: 'message', models: { predict: { model: 'm-chat' } }, source: 'sms', text },
  ]);

  const latest = page.locator('details').first();
  const memory = latest.getByRole('listitem', { name: 'Ask memory' });
  await expect(memory).toContainText("Known, but the choices don't settle it");
  await expect(memory).toContainText('just this once');
  const history = latest.getByRole('region', { name: 'Payee history' });
  await expect(history).toContainText('UPI payments to people of ₹421 to ₹1,263, last 6 months');
  await expect(history.getByRole('listitem').first()).toContainText('4 payments, 2 at about this time of day');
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
  await page.getByRole('radio', { name: 'Statement or receipt' }).click();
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

const statement = (addsUp: boolean, reasons?: string[]) => ({
  addsUp, reasons,
  sections: [{ accountLabel: 'Everyday Bank', accountNumber: 'XX4523', kind: 'bank', periodStart: '2026-12-01', periodEnd: '2026-12-31', openingBalance: 1000, closingBalance: 1300,
    rows: [{ date: '2026-12-03', description: 'RENT', payee: 'Rent', amount: 200, direction: 'debit', balance: 800, rewardPoints: 24 }, { date: '2026-12-09', description: 'SALARY', payee: 'Employer', amount: 500, direction: 'credit', balance: 1300 }] }],
});

test('a model says what a file is, and the person can correct it', async ({ page }) => {
  const { asked } = await open(page, (body) =>
    body.as === 'statement'
      ? [
          { step: 'statement.extract', state: 'running', doing: 'reading pages with gemma-home, 1 of 2 done' },
          { step: 'statement.extract', state: 'done', ms: 41000, output: { ...statement(false, ["section 1: rows don't add up to the opening and closing balance"]), instead: true } },
          { step: 'statement.fallback', state: 'done', ms: 38000, output: statement(true) },
          { step: 'end', state: 'done', output: { statement: statement(true), kept: 'statement.fallback' } },
        ]
      : [
          { step: 'identify', state: 'done', ms: 900, output: { kind: 'other', why: 'a letter from a bank' } },
          { step: 'end', state: 'done', output: { file: 'other' } },
        ]);
  await page.getByRole('radio', { name: 'Statement or receipt' }).click();
  const form = page.getByRole('form', { name: 'Try it out' });
  await form.getByLabel("PDF, photo or a bank's CSV").setInputFiles({ name: 'december.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4 made up') });
  await form.getByLabel('PDF password (optional)').fill('hunter2');
  // Each reader is a way to use the same model.
  await expect(form.getByLabel(/^Read the statement/).getByRole('option')).toHaveText(['Your usual model', 'Text: gemma-home', 'Pictures: gemma-home']);
  await form.getByLabel(/^Read the statement/).selectOption({ label: 'Text: gemma-home' });
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.getByText('Because: a letter from a bank')).toBeVisible();
  await page.getByRole('button', { name: 'Read it as a statement' }).click();
  await expect(page.getByText('2 rows, and they add up to the printed balances.').first()).toBeVisible();
  await expect(page.getByText(/The second reading was better, so it would wait for you in Reconcile/)).toBeVisible();
  const first = page.locator('details').first().getByRole('listitem', { name: 'Read the statement' });
  await expect(first).toContainText("2 rows, but they couldn't be confirmed.");
  await expect(first).toContainText('reads only a bank’s CSV, so a model read this PDF instead');
  await page.getByRole('listitem', { name: 'Read it again' }).getByRole('button', { name: '2 rows' }).click();
  await expect(page.getByRole('cell', { name: 'SALARY' })).toBeVisible();
  await expect(page.getByRole('row', { name: /RENT/ }).getByRole('cell').last()).toHaveText('24');
  await page.screenshot({ path: 'test-results/try-statement.png', fullPage: true });
  const file = Buffer.from('%PDF-1.4 made up').toString('base64');
  const models = { 'statement.extract': { model: 'm-chat', adapter: 'llm' } };
  expect(asked).toEqual([
    { kind: 'file', models, files: [file], password: 'hunter2' },
    { kind: 'file', models, files: [file], password: 'hunter2', as: 'statement' },
  ]);
  await expect(page.locator('details').first().getByRole('button', { name: 'Read it as a receipt' })).toBeVisible();
});

test('a reading is compared with the bank\'s own CSV, row by row', async ({ page }) => {
  const row = (date: string, description: string, amount: number, direction = 'debit') => ({ date, description, amount, direction });
  const rent = row('2026-12-03', 'UPI-RAMESH PATIL-RENT DECEMBER', 20000);
  const salary = row('2026-12-05', 'NEFT CR-ACME LTD-SALARY', 90000, 'credit');
  const compared = {
    rows: 118, right: 114,
    wrong: [{ bank: rent, read: { ...rent, amount: 2000 }, wrong: ['amount'] }, { bank: salary, read: { ...salary, date: '2026-12-06', direction: 'debit' }, wrong: ['date', 'direction'] },
      { bank: { ...row('2026-12-09', 'BOOK SHOP', 1200), rewardPoints: 24 }, read: { ...row('2026-12-09', 'BOOK SHOP', 1200), rewardPoints: 12 }, wrong: ['points'] }],
    missing: [row('2026-12-31', 'UPI-TEA STALL-tea@ybl', 20)], extra: [row('2026-12-04', 'CLOSING BALANCE', 555)],
    bankFrom: '2026-12-01', bankTo: '2026-12-31', readFrom: '2026-12-01', readTo: '2026-12-30',
  };
  const { asked } = await open(page, () => [
    { step: 'statement.extract', state: 'done', ms: 41000, output: statement(false) },
    { step: 'compare', state: 'done', ms: 3, output: { first: compared } },
    { step: 'end', state: 'done', output: { statement: statement(false), kept: 'statement.extract', compared } },
  ]);
  await page.getByRole('radio', { name: 'Statement or receipt' }).click();
  const form = page.getByRole('form', { name: 'Try it out' });
  const pdf = { name: 'december.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4 made up') };
  const csv = { name: 'december.csv', mimeType: 'text/csv', buffer: Buffer.from('Date,Narration') };
  const main = form.getByLabel("PDF, photo or a bank's CSV");
  const other = form.getByLabel(/The same statement as the bank's CSV/);
  await expect(other).toHaveCount(0);
  await main.setInputFiles(pdf);
  await form.getByRole('combobox', { name: /^What it is/ }).selectOption('receipt');
  await expect(other).toHaveCount(0);
  await form.getByRole('combobox', { name: /^What it is/ }).selectOption('statement');
  await other.setInputFiles(csv);
  await expect(form.getByText('What is read from december.pdf will be compared with december.csv, row by row.')).toBeVisible();
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.getByText("Against the bank's CSV: 114 of 118 rows right, 3 wrong, 1 missing, 1 not in the CSV.")).toBeVisible();
  await expect(page.locator('summary')).toContainText('114 of 118 rows right');
  const step = page.getByRole('listitem', { name: "Compare with the bank's CSV" });
  const wrong = step.getByRole('region', { name: 'Read wrong' });
  await expect(wrong).toContainText('Amount: ₹20,000, read as ₹2,000');
  await expect(wrong).toContainText('Date: 5 Dec 2026, read as 6 Dec 2026');
  await expect(wrong).toContainText('Money: in, read as out');
  await expect(wrong).toContainText('Reward points: 24, read as 12');
  await expect(step.getByRole('region', { name: 'Missing' })).toContainText('UPI-TEA STALL-tea@ybl');
  await expect(step.getByRole('region', { name: 'Not in the CSV' })).toContainText('CLOSING BALANCE');
  await expect(step).toContainText('If the two files cover different days');
  await step.screenshot({ path: 'test-results/try-compare.png' });

  // Both chosen at once come to the same.
  await main.setInputFiles([csv, pdf]);
  await expect(other).toHaveCount(0);
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.locator('details')).toHaveCount(2);
  const sent = { kind: 'file', models: {}, files: [pdf.buffer.toString('base64')], as: 'statement', bankCsv: csv.buffer.toString('base64') };
  expect(asked).toEqual([sent, sent]);
  await page.setViewportSize({ width: 390, height: 1400 });
  const phoneStep = page.locator('details').first().getByRole('listitem', { name: "Compare with the bank's CSV" });
  expect((await form.boundingBox())!.width, 'the form fits a phone').toBeLessThan(390);
  await page.screenshot({ path: 'test-results/try-phone.png' });
  await phoneStep.screenshot({ path: 'test-results/try-compare-phone.png' });
});

test('the person can let the cloud models they pick see everything', async ({ page }) => {
  const { asked } = await open(page, () => [
    { step: 'statement.extract', state: 'done', ms: 9000, output: statement(true) },
    { step: 'end', state: 'done', output: { statement: statement(true), kept: 'statement.extract' } },
  ]);
  const cloud = { id: 'm-cloud', providerId: 'p2', provider: 'openrouter', kind: 'chat', slug: 'haiku', isDefault: false, enabled: true, priority: 2 };
  const home = { ...cloud, id: 'm-chat', providerId: 'p1', provider: 'ollama', slug: 'gemma-home', isDefault: true };
  await page.route('**/api/ai-providers', (route) => route.fulfill({ json: [{ id: 'p1', provider: 'ollama', enabled: true }, { id: 'p2', provider: 'openrouter', enabled: true }] }));
  await page.route('**/api/ai-models', (route) => route.fulfill({ json: [home, cloud] }));
  await page.reload();
  await page.getByRole('radio', { name: 'Try it out' }).click();
  await page.getByRole('radio', { name: 'Statement or receipt' }).click();
  const form = page.getByRole('form', { name: 'Try it out' });
  await form.getByLabel("PDF, photo or a bank's CSV").setInputFiles({ name: 'december.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.4 made up') });
  await form.getByRole('combobox', { name: /^What it is/ }).selectOption('statement');
  const model = form.getByLabel(/^Read the statement/);
  await expect(model.getByRole('option')).toHaveText(['Your usual model', 'Text: gemma-home', 'Pictures: gemma-home']);
  const all = form.getByRole('checkbox', { name: /Let the cloud models I pick see everything/ });
  await expect(all).not.toBeChecked();
  await expect(form.getByText(/your home address/)).toBeVisible();
  await all.check();
  await model.selectOption({ label: 'Text: haiku' });
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.locator('summary')).toContainText('haiku · cloud models saw everything');
  await page.screenshot({ path: 'test-results/try-show-all.png' });

  // Without it the cloud model is no longer picked either.
  await all.uncheck();
  await expect(model).toHaveValue('');
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.locator('details')).toHaveCount(2);
  const sent = { kind: 'file', files: [Buffer.from('%PDF-1.4 made up').toString('base64')], as: 'statement' };
  expect(asked).toEqual([{ ...sent, full: true, models: { 'statement.extract': { model: 'm-cloud', adapter: 'llm' } } }, { ...sent, models: {} }]);
});

const japan = { text: 'trip to japan 10/12 to 22/12 2026', start: '2026-12-10T00:00:00Z', end: '2026-12-22T00:00:00Z' };
const dinner = {
  payment: { merchant: 'MCDONALDS SHIBUYA', amount: 1180, currency: 'JPY', day: '2026-12-15T00:00:00Z' },
  events: [japan], usualCategory: 'Dining Out', tags: ['Office'],
  past: [{ text: "McDonald's", day: '2026-11-28T00:00:00Z', amount: 420, category: 'Dining Out' }],
};
const decision = {
  categoryName: 'Travel', tags: [{ name: 'Japan', new: true }], event: japan.text, onlyThis: true, why: 'Paid in yen in Tokyo, on day 6 of the trip.',
  lookups: [{ in: 'payments', for: 'tokyo', found: [{ text: 'Tokyo hotel', day: '2026-11-03T00:00:00Z', amount: 38200, category: 'Travel' }] }],
};

test('a model weighs what is going on, and says why', async ({ page }) => {
  const { asked } = await open(page, () => [
    { step: 'check', state: 'done', ms: 400, output: { messageType: 'transaction', isTransaction: true, type: 'debit', confidence: 0.98 } },
    { step: 'gather', state: 'done', ms: 12, output: { ...dinner, left: [{ text: 'ladakh june 2025' }], think: true } },
    { step: 'decide', state: 'done', ms: 9200, output: decision, calls: [call('gemma-home', 'PAYMENT', '{"action":"file"}')] },
    { step: 'end', state: 'done', output: { decision, payee: "McDonald's", review: "It isn't in rupees, so enter the amount your bank took.",
      verdict: { isTransaction: true, type: 'debit' }, entities: { amount: 1180, currency: 'JPY', date: '2026-12-15T00:00:00Z' } } },
  ]);
  const form = page.getByRole('form', { name: 'Try it out' });
  await form.getByLabel('Message', { exact: true }).fill('Your card was used for JPY 1180.00 at MCDONALDS SHIBUYA on 15-12-26.');
  await form.getByRole('radio', { name: "Weigh what's going on" }).click();
  await expect(form.getByLabel('Choose a category')).toHaveCount(0);
  await form.getByLabel("What's going on", { exact: true }).fill(`${japan.text}\n\nladakh june 2025`);
  await form.getByLabel('Where your phone was (optional)').fill('Tokyo');
  await form.getByLabel('Weigh it and decide').selectOption('gemma-home');
  await form.getByRole('button', { name: 'Try it' }).click();
  await expect(page.getByText("JPY 1180 to McDonald's would be added in Travel · #Japan (new tag), waiting for your approval.")).toBeVisible();
  await expect(page.getByText(/A real one would wait in Review first/)).toBeVisible();
  const gather = page.getByRole('listitem', { name: 'Gather what might matter' });
  await expect(gather).toContainText('10 Dec 2026 to 22 Dec 2026');
  await expect(gather).toContainText('Too far from this payment to matter: ladakh june 2025');
  const decide = page.getByRole('listitem', { name: 'Weigh it and decide' });
  await expect(decide).toContainText('Paid in yen in Tokyo, on day 6 of the trip.');
  await decide.getByRole('button', { name: 'Looked for “tokyo” in your payments: 1 found' }).click();
  await expect(decide.getByText('Tokyo hotel')).toBeVisible();
  await page.screenshot({ path: 'test-results/try-decide.png', fullPage: true });
  expect(asked[0]).toMatchObject({ kind: 'message', agent: true, events: [japan.text, 'ladakh june 2025'], place: 'Tokyo', models: { decide: { model: 'm-chat' } } });
});

test('made-up cases score a model, wrong ones first', async ({ page }) => {
  const { asked } = await open(page, () => [
    { step: 'case.trip-food', state: 'done', ms: 8000, output: { title: 'Fast food abroad, during the trip', situation: dinner, decision, wrong: [], right: true } },
    { step: 'case.trip-subscription', state: 'done', ms: 7000, output: { title: 'A streaming subscription renews during the trip', situation: dinner, decision, wrong: ['it belongs in Subscriptions', 'it should have no tag'], right: false } },
    { step: 'case.trip-emi', state: 'failed', ms: 60000, output: { title: 'The home loan EMI', situation: dinner, wrong: [], right: false }, error: 'The model took too long to answer.' },
    { step: 'end', state: 'done', output: { right: 1, cases: 3 } },
  ]);
  await page.getByRole('radio', { name: 'Test cases' }).click();
  const form = page.getByRole('form', { name: 'Try it out' });
  await form.getByLabel('Weigh it and decide').selectOption('gemma-home');
  await form.getByRole('checkbox', { name: /Show a cloud model everything/ }).uncheck();
  await form.getByRole('button', { name: 'Run the 20 cases' }).click();
  await expect(page.getByText('gemma-home · 1 of 3 right · blanks on for cloud models')).toBeVisible();
  const wrong = page.getByRole('region', { name: 'Wrong' });
  await expect(wrong).toContainText('it belongs in Subscriptions, it should have no tag');
  await expect(page.getByRole('region', { name: 'Failed' })).toContainText('The model took too long to answer.');
  await wrong.getByRole('button', { name: /A streaming subscription/ }).click();
  await expect(wrong.getByText('Paid in yen in Tokyo, on day 6 of the trip.')).toBeVisible();
  await page.screenshot({ path: 'test-results/try-cases.png', fullPage: true });
  expect(asked).toEqual([{ kind: 'cases', full: false, models: { decide: { model: 'm-chat' } } }]);
});
