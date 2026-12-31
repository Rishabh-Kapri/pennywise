import { expect, test, type Page } from '@playwright/test';
import { demo } from './support';

const at = '2026-12-23T14:11:00Z';
const text = 'Dear customer, INR 842.00 was debited from your account ending 4523 for a payment to CORNER BISTRO on 23-12-26. If this wasn’t you, call your bank.';
const message = { source: 'email', sender: 'Everyday Bank', receivedAt: at };
const verdict = { messageType: 'transaction', isTransaction: true, type: 'debit' };
const entities = { account: '4523', merchant: 'CORNER BISTRO', amount: 842, date: '2026-12-23T00:00:00Z' };

// The demo stack has no job queue, so /api/jobs is a stand-in here.
async function showJobs(page: Page, trees: { rootId: string; jobs: Record<string, unknown>[] }[]) {
  await demo(page);
  await page.setViewportSize({ width: 1280, height: 1300 });
  await page.route(/\/api\/jobs(\/|\?|$)/, (route) => {
    const id = new URL(route.request().url()).pathname.split('/api/jobs')[1].slice(1);
    if (id) return route.fulfill({ json: trees.flatMap((tree) => tree.jobs).find((job) => job.id === id) });
    return route.fulfill({ json: { enabled: true, counts: { running: 0, queued: 0, retrying: 0, failed: 0, done: 3 }, failures: [], trees, total: trees.length } });
  });
}
/** The rows fold open first. */
async function shot(page: Page, name: string) {
  await page.waitForTimeout(600);
  await page.screenshot({ path: `test-results/${name}.png` });
}
const job = (id: string, type: string, more: object = {}) => ({
  id, type, queue: 'cipher', status: 'succeeded', attempt: 1, maxAttempts: 3, runAt: at, createdAt: at, events: [], message: { ...message, text }, ...more,
});

test('an email shows what each step read from it', async ({ page }) => {
  await showJobs(page, [{
    rootId: 'a',
    jobs: [
      job('a', 'message.received', { label: 'Payment alert', source: 'email', payload: message }),
      job('b', 'message.extract', { parentId: 'a' }),
      job('c', 'message.verify', { parentId: 'b' }),
      job('d', 'message.lookup', { parentId: 'c' }),
      job('e', 'transaction.create', {
        parentId: 'd', transactionIds: ['t1'],
        payload: { message, verdict, entities: { ...entities, channel: 'UPI' }, prediction: { payeeName: 'Corner Bistro', categoryName: 'Dining Out', source: 'memory' } },
      }),
      job('f', 'pipeline.report', { parentId: 'e', label: 'transaction_created', payload: { message } }),
    ],
  }]);
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.goto('/settings?section=jobs');
  await page.getByRole('button', { name: /Transaction created Message/ }).first().click();

  const fact = (label: string) => page.locator('dl > div', { has: page.getByText(label, { exact: true }) }).locator('dd');
  await expect(page.getByText('Added to your budget')).toBeVisible();
  await expect(fact('Category')).toHaveText('Dining Out');
  await expect(fact('Amount')).toHaveText('₹842');
  await expect(page.locator('mark[data-on]')).toHaveText(['INR 842.00', '4523', 'CORNER BISTRO', '23-12-26']);
  await expect(page.getByRole('link', { name: 'Open transaction' })).toHaveAttribute('href', '/transactions/t1');
  await shot(page, 'job-trail');

  await page.getByRole('button', { name: /Predict.*skipped/ }).click();
  await expect(page.getByText('Skipped: the category was already known.')).toBeVisible();
  await page.getByRole('button', { name: /Check.*done/ }).click();
  await expect(page.getByText('Is this a payment at all?')).toBeVisible();
  await expect(fact('Kind')).toHaveText('Payment');
  await expect(fact('Amount')).toHaveText('Not known yet');
  await expect(page.locator('mark[data-on]')).toHaveCount(0);
  await expect(page.getByText('Not added yet')).toBeVisible();
  await shot(page, 'job-trail-check');
  await page.setViewportSize({ width: 390, height: 1700 });
  await shot(page, 'job-trail-phone');
});

test('a parked email and a refund email say how they ended', async ({ page }) => {
  const refund = 'Your refund of Rs.1,840.50 for order 4400112233 is on its way.';
  await showJobs(page, [
    {
      rootId: 'p',
      jobs: [
        job('p', 'message.received', { label: 'Parked alert', source: 'email', payload: message }),
        job('q', 'message.extract', { parentId: 'p' }),
        job('r', 'message.verify', { parentId: 'q', payload: { message, verdict, entities } }),
        job('s', 'pipeline.report', {
          parentId: 'r', label: 'needs_review',
          payload: { message, reason: "The details read from this message don't match it.", review: { step: 'verify', text, entities, unsure: ['amount'] } },
        }),
      ],
    },
    {
      rootId: 'x',
      jobs: [
        job('x', 'message.received', { label: 'Refund initiated', source: 'email', payload: message }),
        job('y', 'message.extract', {
          parentId: 'x', message: { ...message, text: refund },
          payload: { message, verdict: { messageType: 'refund', isTransaction: false } },
          result: { output: { party: 'Railbook', amount: 1840.5, dueDate: '2027-01-02', reference: '4400112233' } },
        }),
        // Saving the refund and the report both follow the same step.
        job('z', 'refund.save', { parentId: 'y' }),
        job('w', 'pipeline.report', { parentId: 'y', label: 'refund', payload: { message } }),
      ],
    },
  ]);
  await page.goto('/settings?section=jobs');
  await page.getByRole('button', { name: /1 of 2 messages needs attention/ }).click();
  const row = (name: RegExp) => page.getByRole('button', { name });
  await row(/^Parked alert/).click();
  await expect(page.getByText("The details read from this message don't match it.")).toBeVisible();
  await expect(page.getByText('unsure')).toHaveCount(1);
  await expect(page.getByText('Waiting for you')).toBeVisible();
  await shot(page, 'job-parked');
  await row(/^Parked alert/).click();

  await page.getByRole('button', { name: /^No new transaction/ }).click();
  await row(/^Refund initiated/).click();
  await expect(page.getByText('A shop says money is coming back.')).toBeVisible();
  await expect(page.getByText('Railbook', { exact: true })).toBeVisible();
  await expect(page.locator('mark[data-on]')).toHaveText(['Rs.1,840.50']);
  await shot(page, 'job-refund');
});

test('an opened email gets the full width, whatever it came to', async ({ page }) => {
  const other = (id: string, label: string) => ({
    rootId: id,
    jobs: [
      job(id, 'message.received', { label, source: 'email', payload: message, result: { output: { messageType: 'none', isTransaction: false } } }),
      job(`${id}r`, 'pipeline.report', { parentId: id, label: 'not_transaction', payload: { message, reason: 'not a transaction' } }),
    ],
  });
  await showJobs(page, [
    {
      rootId: 'a',
      jobs: [
        job('a', 'message.received', { label: 'You have done a UPI txn. Check details!', source: 'email', payload: message }),
        job('e', 'transaction.create', { parentId: 'a', transactionIds: ['t1'], payload: { message, verdict, entities } }),
        job('f', 'pipeline.report', { parentId: 'e', label: 'transaction_created', payload: { message } }),
      ],
    },
    other('g', '[asha/kitchen-app] PR run failed: Validate - Tidy the Home page (869072d)'),
    other('h', 'Your grocery order was delivered'),
  ]);
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.goto('/settings?section=jobs');
  await page.getByRole('button', { name: /3 (emails|messages)/ }).first().click();
  await page.getByRole('button', { name: /^No new transaction/ }).click();
  await page.getByRole('button', { name: /^Your grocery order/ }).click();
  const width = async (name: RegExp) => (await page.getByRole('button', { name }).boundingBox())!.width;
  expect(await width(/^\[asha\/kitchen-app\]/)).toBe(await width(/^You have done a UPI txn/));
  await shot(page, 'job-wide');
});

test('a day of jobs reads as one list', async ({ page }) => {
  const clock = (hour: number, minute = 0) => new Date(2026, 11, 23, hour, minute).toISOString();
  const text = (id: string, source: string, outcome: string, createdAt: string) => ({
    rootId: id,
    jobs: [
      job(id, 'message.received', { label: `Alert ${id}`, source, payload: message, createdAt }),
      job(`${id}r`, 'pipeline.report', { parentId: id, label: outcome, payload: { message }, createdAt }),
    ],
  });
  const bill = (id: string, receipt: object, createdAt: string) => ({
    rootId: id,
    jobs: [job(id, 'receipt.read', { receipt, createdAt }), job(`${id}s`, 'receipt.save', { parentId: id, receipt, createdAt })],
  });
  const attached = (id: string, createdAt: string) => ({
    rootId: id,
    jobs: [job(id, 'receipt.read', { createdAt, receipt: { status: 'attached', items: 4, transactionId: 't2', payment: { payee: 'Metro Mart', amount: 255 } } })],
  });
  await showJobs(page, [
    text('a', 'sms', 'transaction_created', clock(13, 28)),
    text('b', 'sms', 'not_transaction', clock(8, 3)),
    text('m', 'email', 'transaction_created', clock(13, 9)),
    text('n', 'email', 'not_transaction', clock(0, 25)),
    attached('r1', clock(12, 18)),
    attached('r2', clock(8, 26)),
    bill('bill', { status: 'matched', items: 3, transactionId: 't1', payment: { payee: 'Platinum Store', amount: 1249 } }, clock(10, 6)),
    text('p', 'api', 'needs_review', clock(9, 0)),
    // Another day, or the two bills would share a row.
    bill('gone', { status: 'removed' }, new Date(2026, 11, 22, 10, 9).toISOString()),
  ]);
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.goto('/settings?section=jobs');
  await expect(page.getByRole('button', { name: /1 transaction from 2 messages SMS.*1 transactions created.*1 no new transaction.*8:03.*1:28/ })).toBeVisible();
  await expect(page.getByRole('button', { name: /Bill attached to a payment Platinum Store · ₹1,249/ })).toBeVisible();
  await expect(page.getByRole('button', { name: /Bill removed Discarded, or its file was deleted/ })).toBeVisible();
  await shot(page, 'job-list');
  await page.getByRole('button', { name: /1 transaction from 2 messages SMS/ }).click();
  await expect(page.getByRole('button', { name: /^Alert a/ })).toBeVisible();
  await shot(page, 'job-list-open');
  await page.setViewportSize({ width: 390, height: 1300 });
  await shot(page, 'job-list-phone');
});
