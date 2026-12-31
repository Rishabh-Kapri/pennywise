import { expect, test } from '@playwright/test';
import { demo } from './support';

// The demo stack has no job queue, so /api/jobs is a stand-in here.
test('technical details show the original message and what the model got', async ({ page }) => {
  await demo(page);
  const at = new Date().toISOString();
  const message = { source: 'email', subject: 'UPI txn', sender: 'alerts@example.com', text: 'Dear Asha Verma,\n\nRs.640.00 debited' };
  const step = (id: string, type: string, more: object) => ({
    id, type, queue: 'cipher', status: 'succeeded', attempt: 1, maxAttempts: 3, runAt: at, createdAt: at, message, events: [], ...more,
  });
  const usage = { calls: 1, failed: 0, inputTokens: 10, outputTokens: 2, costMicros: 0, model: 'some/model', cloud: true };
  const jobs = [
    step('a', 'message.received', {
      label: 'UPI txn', source: 'email', usage,
      sent: [{
        provider: 'openrouter', model: 'some/model', cloud: true, status: 'ok', filter: 'redacted', sentAt: at,
        parts: [{ role: 'message', text: 'Dear [name 1], Rs.640.00 debited' }, { role: 'questions', text: '{"isTransaction": {}}' }],
      }],
    }),
    step('b', 'message.extract', { parentId: 'a', usage }),
    step('c', 'pipeline.report', { parentId: 'b', label: 'not_transaction', queue: 'pennywise' }),
  ];
  await page.route(/\/api\/jobs(\/|\?|$)/, (route) => {
    const id = new URL(route.request().url()).pathname.split('/api/jobs')[1].slice(1);
    if (id) return route.fulfill({ json: jobs.find((job) => job.id === id) });
    return route.fulfill({ json: { enabled: true, counts: { running: 0, queued: 0, retrying: 0, failed: 0, done: 3 }, failures: [], trees: [{ rootId: 'a', jobs }], total: 1 } });
  });

  await page.goto('/settings?section=jobs');
  await page.getByRole('button', { name: /Not a transaction Message/ }).first().click();
  await page.getByRole('button', { name: /^No new transaction/ }).click();
  await page.getByRole('button', { name: /^UPI txn/ }).click();
  await page.getByRole('button', { name: 'Technical details' }).click();
  await page.getByRole('group', { name: 'Pipeline jobs' }).getByRole('button', { name: 'Check' }).click();

  await expect(page.locator('section', { has: page.getByRole('heading', { name: 'Original message' }) }).last()).toContainText('Dear Asha Verma');
  await expect(page.getByText('Sent to some/model')).toBeVisible();
  await expect(page.locator('mark')).toHaveText('[name 1]');
  await expect(page.getByText('isTransaction')).toBeHidden();
  await page.getByRole('button', { name: 'Show questions and choices' }).click();
  await expect(page.getByText('isTransaction')).toBeVisible();

  // A step from before requests were kept says so.
  await page.getByRole('group', { name: 'Pipeline jobs' }).getByRole('button', { name: 'Extract' }).click();
  await expect(page.getByText("What this step sent wasn't kept")).toBeVisible();
});
