import { expect, test } from '@playwright/test';
import { demo } from './support';

test('saving a rule that was deleted elsewhere says so and drops it from the list', async ({ page }) => {
  const api = await demo(page);
  const stamp = Date.now();
  const payee = await api.post('payees', { name: `Corner shop ${stamp}` });
  const path = `payees/${payee.id}/rules`;
  await api.post(path, { matchString: `CORNER ${stamp}`, matchType: 'EXACT' });
  const [rule] = await api.get(path);

  await page.goto('/payees');
  await page.getByRole('tab', { name: /Rules/ }).click();
  const row = page.getByRole('row').filter({ hasText: rule.matchString });
  await row.getByRole('button', { name: 'Edit rule' }).click();
  await page.getByPlaceholder('swiggy@axisbank').fill(`CORNER NEW ${stamp}`);
  expect((await api.send('DELETE', `${path}/${rule.id}`)).ok()).toBeTruthy();
  await page.getByRole('button', { name: 'Save rule' }).click();

  await expect(page.getByText("This rule was deleted or moved, so your change wasn't saved")).toBeVisible();
  await expect(page.getByText('Rule updated', { exact: true })).toHaveCount(0);
  await expect(page.getByPlaceholder('swiggy@axisbank')).toHaveCount(0);
  await expect(row).toHaveCount(0);
  expect(await api.get(path)).toBeNull();
});
