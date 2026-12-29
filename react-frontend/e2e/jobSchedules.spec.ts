import { expect, test } from '@playwright/test';
import { demo } from './support';

// The demo has no job queue, so the server's answers are stand-ins.
test('clearing old jobs is off until the owner turns it on', async ({ page }) => {
  await demo(page);
  let cleanup: Record<string, unknown> = { enabled: false, keepDays: 30, every: '12h', canEdit: true };
  const saved: unknown[] = [];
  await page.route('**/api/jobs/schedules', (route) => route.fulfill({ json: { enabled: true, schedules: [], cleanup } }));
  await page.route('**/api/jobs/cleanup', (route) => {
    const settings = route.request().postDataJSON();
    saved.push(settings);
    cleanup = { ...settings, canEdit: true, ...(settings.enabled && { nextRunAt: new Date(Date.now() + 3_600_000).toISOString() }) };
    return route.fulfill({ json: cleanup });
  });

  await page.goto('/settings?section=jobs&view=schedules');
  const card = page.getByRole('region', { name: 'Clear old jobs' });
  await expect(card.getByRole('radio', { name: 'Off' })).toBeChecked();
  await expect(card.getByText('emails behind your bills')).toBeVisible();
  await expect(card.getByRole('combobox')).toHaveCount(0);

  await card.getByRole('radio', { name: 'On' }).click();
  await card.getByLabel('Keep jobs for').selectOption('90');
  await expect(card.getByLabel('Keep jobs for')).toBeEnabled();
  await card.getByLabel('Check').selectOption('week');
  await expect(card.getByText("Hasn't run yet")).toBeVisible();
  await expect.poll(() => saved.at(-1)).toEqual({ enabled: true, keepDays: 90, every: 'week' });
  await expect(card.getByRole('radio', { name: 'On' })).toBeChecked();
  await expect(card.getByRole('radio', { name: 'Off' })).not.toBeChecked();
  await page.screenshot({ path: 'test-results/job-schedules.png', animations: 'disabled' });

  // A member sees it but can't change it.
  cleanup = { ...cleanup, canEdit: false };
  await page.reload();
  await expect(card.getByText("Only the budget's owner can change this.")).toBeVisible();
  await expect(card.getByRole('radio', { name: 'Off' })).toBeDisabled();
});
