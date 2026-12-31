import { expect, test } from '@playwright/test';
import { demo } from './support';

// The demo stack has no job queue and the demo account can't run jobs, so the
// account and /api/jobs are stand-ins here.
test('a finished email can be run again, and says when its payment is in the way', async ({ page }) => {
  const api = await demo(page);
  // The onboarding spec may have finished setup for this budget already.
  const { step } = await api.get('onboarding');
  await page.evaluate(() => {
    for (const [key, value] of Object.entries(localStorage)) {
      localStorage.setItem(key, value.replaceAll('demo@pennywise.local', 'someone@pennywise.local'));
    }
  });
  const at = new Date().toISOString();
  const email = (id: string, subject: string, outcome: string) => ({
    rootId: id,
    jobs: [
      { id, type: 'message.received', queue: 'cipher', status: 'succeeded', attempt: 1, maxAttempts: 3, label: subject, source: 'email', runAt: at, createdAt: at },
      { id: `${id}-end`, parentId: id, type: 'pipeline.report', queue: 'pennywise', status: 'succeeded', attempt: 1, maxAttempts: 3, label: outcome, runAt: at, createdAt: at },
    ],
  });
  let trees = [email('ticket', 'Cancel ticket', 'not_transaction'), email('coffee', 'You paid for coffee', 'transaction_created')];
  const asked: string[] = [];
  await page.route(/\/api\/jobs(\/|\?|$)/, (route) => {
    const id = new URL(route.request().url()).pathname.split('/api/jobs')[1].slice(1);
    if (route.request().method() === 'POST') {
      asked.push(id);
      if (id.startsWith('coffee')) {
        return route.fulfill({ status: 409, json: { error: 'This message already has a payment. Delete that payment first, then run it again.' } });
      }
      trees = trees.filter((tree) => tree.rootId !== 'ticket');
      return route.fulfill({ json: { status: 'queued' } });
    }
    const job = trees.flatMap((tree) => tree.jobs).find((j) => j.id === id);
    if (!id) return route.fulfill({ json: { enabled: true, counts: { running: 0, queued: 0, retrying: 0, failed: 0, done: 4 }, failures: [], trees, total: trees.length } });
    return job ? route.fulfill({ json: { ...job, events: [] } }) : route.fulfill({ status: 404, json: {} });
  });

  await page.goto('/settings?section=jobs');
  if (step !== 'done') {
    await page.getByRole('button', { name: 'Finish setup later' }).click();
    await page.goto('/settings?section=jobs');
  }
  await page.getByRole('button', { name: /1 transaction from 2 messages/ }).click();
  await page.getByRole('button', { name: /You paid for coffee/ }).click();
  await page.getByRole('button', { name: 'Run again' }).click();
  await expect(page.getByText('Delete that payment first')).toBeVisible();
  await page.getByRole('button', { name: /You paid for coffee/ }).click();

  const skipped = page.getByRole('button', { name: /^No new transaction/ });
  if ((await skipped.getAttribute('aria-expanded')) === 'false') await skipped.click();
  await page.getByRole('button', { name: /Cancel ticket/ }).click();
  await expect(page.getByRole('button', { name: 'Run again' })).toHaveCount(1);
  await page.screenshot({ path: 'test-results/run-again.png' });
  await page.getByRole('button', { name: 'Run again' }).click();
  await expect(page.getByText('Running it again')).toBeVisible();
  await expect(page.getByRole('button', { name: /Cancel ticket/ })).toBeHidden();
  expect(asked).toEqual(['coffee/run-again', 'ticket/run-again']);
});
