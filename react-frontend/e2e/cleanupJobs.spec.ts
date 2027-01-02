import { expect, test } from '@playwright/test';
import { demo } from './support';

// The demo stack has no job queue, so /api/jobs is a stand-in here.
test('clearing old jobs says what it did', async ({ page }) => {
  await demo(page);
  const at = new Date().toISOString();
  const job = {
    id: 'prune', type: 'jobs.prune', queue: 'pennywise', status: 'succeeded', attempt: 1, maxAttempts: 3,
    clearedJobs: 34, runAt: at, createdAt: at,
  };
  await page.route(/\/api\/jobs(\/|\?|$)/, (route) => {
    const id = new URL(route.request().url()).pathname.split('/api/jobs')[1].slice(1);
    if (!id) {
      return route.fulfill({
        json: {
          enabled: true, counts: { running: 0, queued: 0, retrying: 0, failed: 0, done: 1 }, failures: [],
          trees: [{ rootId: job.id, jobs: [job] }], total: 1,
        },
      });
    }
    if (id !== job.id) return route.fulfill({ status: 404, json: {} });
    const events = [
      { type: 'claimed', status: 'running', attempt: 1, actor: 'w', createdAt: at },
      { type: 'completed', status: 'succeeded', attempt: 1, actor: 'w', durationMs: 840, createdAt: at },
    ];
    return route.fulfill({ json: { ...job, payload: { keepDays: 30 }, result: { cleared: 34 }, events } });
  });

  await page.emulateMedia({ colorScheme: 'dark' });
  await page.goto('/settings?section=jobs');
  await page.getByRole('button', { name: '34 old jobs cleared' }).first().click();
  await expect(page.getByText('The copies of messages kept by old finished jobs were removed.')).toBeVisible();
  await page.getByRole('button', { name: 'Technical details' }).click();
  await expect(page.getByText('Attempt 1')).toBeVisible();
  await page.screenshot({ path: 'test-results/cleanup-job.png', fullPage: true });
});
