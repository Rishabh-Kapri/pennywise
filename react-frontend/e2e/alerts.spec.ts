import { expect, test } from '@playwright/test';
import { demo } from './support';

const daysAhead = (n: number) => new Date(Date.now() + n * 86400000).toISOString().slice(0, 10);

test('a reminder shows until the bill is settled', async ({ page }) => {
  const api = await demo(page);
  const party = Array.from({ length: 10 }, () => String.fromCharCode(97 + Math.floor(Math.random() * 26))).join('');
  await api.post('bills', { party, amount: 640, dueDate: daysAhead(1) });
  await page.reload();
  await page.getByRole('button', { name: /^Notifications: / }).click();
  const reminder = page.getByRole('button', { name: new RegExp(`${party} is due`) });
  await expect(reminder).toBeVisible();
  await page.screenshot({ path: 'test-results/alerts.png' });
  await reminder.click();
  await page.getByRole('region', { name: `${party} bill` }).getByRole('button', { name: 'Mark paid' }).click();
  await expect(page.getByRole('region', { name: `${party} bill` })).toBeHidden();
  await page.getByRole('button', { name: /^Notifications/ }).click();
  await expect(reminder).toBeHidden();
});
