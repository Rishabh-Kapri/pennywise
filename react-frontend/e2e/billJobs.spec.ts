import { expect, test } from '@playwright/test';
import { demo } from './support';

// The demo stack has no job queue, so /api/jobs is a stand-in here.
test('the job of an uploaded bill says what became of it', async ({ page }) => {
  await demo(page);
  const at = new Date().toISOString();
  const usage = { calls: 19, failed: 17, inputTokens: 6100, outputTokens: 241, costMicros: 720, model: 'some/model', cloud: true };
  const bill = (id: string, receipt: object, hidden = false) => ({
    rootId: id,
    jobs: [
      { id, type: 'receipt.read', queue: 'cipher', status: 'succeeded', attempt: 1, maxAttempts: 3, receipt, private: hidden, usage, runAt: at, createdAt: at },
      { id: `${id}-save`, parentId: id, type: 'receipt.save', queue: 'pennywise', status: 'succeeded', attempt: 1, maxAttempts: 3, receipt, private: hidden, runAt: at, createdAt: at },
    ],
  });
  const trees = [
    bill('added', { status: 'added', items: 12, transactionId: 't1' }),
    bill('waiting', { status: 'waiting', items: 3, problem: "The date couldn't be read." }),
    bill('other', { status: 'private' }, true),
  ];
  for (const [i, payee] of ['Platinum Store', 'DMart', 'Freshbasket'].entries())
    trees.push({ rootId: `r${i}`, jobs: [{ ...bill(`r${i}`, { status: 'attached', items: 4, transactionId: 't2', payment: { payee, amount: 255 + i } }).jobs[0] }] });
  await page.route(/\/api\/jobs(\/|\?|$)/, (route) => {
    const id = new URL(route.request().url()).pathname.split('/api/jobs')[1].slice(1);
    const job = trees.flatMap((tree) => tree.jobs).find((j) => j.id === id);
    if (!id) return route.fulfill({ json: { enabled: true, counts: { running: 0, queued: 0, retrying: 0, failed: 0, done: 6 }, failures: [], trees, total: 3 } });
    if (!job) return route.fulfill({ status: 404, json: {} });
    const events = job.private ? [] : [
      { type: 'claimed', status: 'running', attempt: 1, actor: 'w', createdAt: at },
      { type: 'completed', status: 'succeeded', attempt: 1, actor: 'w', durationMs: 840, createdAt: at },
    ];
    return route.fulfill({ json: { ...job, events } });
  });

  await page.emulateMedia({ colorScheme: 'dark' });
  await page.goto('/settings?section=jobs');
  await page.getByRole('button', { name: 'Bill added as a transaction' }).click();
  await expect(page.getByText('Read 12 items from the bill and added a transaction for it.')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Open transaction' })).toHaveAttribute('href', '/transactions/t1');
  await expect(page.getByText('19 calls, 17 failed').first()).toBeVisible();
  await page.getByRole('button', { name: 'Technical details' }).first().click();
  await expect(page.getByText('Attempt 1')).toBeVisible();
  await expect(page.getByText('Not started yet.')).toBeHidden();
  await page.screenshot({ path: 'test-results/bill-job.png', fullPage: true });

  // One that waits is open already.
  await expect(page.getByText("The date couldn't be read. Finish it at the top of Transactions.")).toBeVisible();
  await expect(page.getByRole('link', { name: 'Finish it' })).toBeVisible();

  await page.getByRole('button', { name: 'Bill read' }).click();
  await expect(page.getByText('Someone else in this budget added this bill.')).toBeVisible();
  await page.screenshot({ path: 'test-results/bill-jobs.png', fullPage: true });

  // Receipts on payments fold into one row, whatever else is between them.
  await expect(page.getByText('Platinum Store')).toHaveCount(0);
  await page.getByRole('button', { name: '3 receipts read' }).click();
  await expect(page.getByRole('button', { name: 'Platinum Store · ₹255' })).toBeVisible();
  await page.getByRole('button', { name: 'DMart · ₹256' }).click();
  await expect(page.getByText('Read 4 items from the receipt.')).toBeVisible();
  await page.screenshot({ path: 'test-results/receipt-jobs.png', fullPage: true });
});
