import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('an asset value changes net worth, not the budget', async ({ page }) => {
  const api = await demo(page);
  const asset = await api.post('accounts', { name: `Gold ${Date.now()}`, type: 'asset', balance: 0 });
  const payeeId = (await api.get('accounts')).find((a: { id: string }) => a.id === asset.id).transferPayeeId;
  await api.post('transactions', { date: day(2), accountId: api.checking.id, payeeId, amount: -10000, note: 'Gold' });
  const point = async () => (await api.get(`reports/networth?accountIds=${asset.id}`)).months.at(-1);
  expect((await point()).assets).toBe(10000);
  await page.goto(`/accounts?account=${asset.id}`);
  const section = page.getByRole('region', { name: 'Value' });
  for (const [date, value] of [[day(1), '11000'], [day(0), '10800.50']]) {
    await section.getByLabel('Worth ₹').fill(value);
    await section.getByLabel('At the end of').fill(date);
    await section.getByRole('button', { name: 'Save value' }).click();
    await expect(section.getByLabel('Worth ₹')).toHaveValue('');
  }
  await expect(section.getByText(/₹10,000 moved in · \+₹80[01]/)).toBeVisible();
  await expect(section.getByText('First value')).toBeVisible();
  await page.screenshot({ path: 'test-results/asset-values.png' });
  expect(await point()).toMatchObject({ assets: 10800.5, investments: 10800.5 });
  await section.getByRole('button', { name: 'Remove' }).first().click();
  await expect(section.getByText('+₹1,000 change in value')).toBeVisible();
});
