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

test('closed assets keep their valuation until reopened', async ({ page }, info) => {
  const api = await demo(page);
  const name = `Sold equipment ${Date.now()}`;
  const { id } = await api.post('accounts', { name, type: 'asset' });
  const account = async () => (await api.get('accounts')).find((a: { id: string }) => a.id === id);
  await api.post('transactions', {
    date: day(1), accountId: api.checking.id, payeeId: (await account()).transferPayeeId, amount: -6000,
  });
  const path = `accounts/${id}/valuations`;
  const worth = async () => (await api.get(`reports/networth?accountIds=${id}`)).months.at(-1).assets;
  const asOf = day(0);
  await api.put(path, { asOf, value: 0 });
  await api.patch(`accounts/${id}`, { name, closed: true });
  expect(await worth()).toBe(0);
  const history = await api.get(path);
  for (const value of [null, 500]) {
    const response = await api.send('PUT', path, { asOf, value });
    console.log('PUT', { asOf, value }, response.status(), await response.text(), 'assets', await worth());
    expect(response.status()).toBe(409);
    expect(await api.get(path)).toEqual(history);
    expect(await worth()).toBe(0);
    expect((await account()).closed).toBe(true);
  }

  await page.goto(`/accounts?account=${id}`);
  const section = page.getByRole('region', { name: 'Value' });
  await expect(section.getByText('First value')).toBeVisible();
  await expect(section.getByText('Reopen this account to change its values.')).toBeVisible();
  await expect(section.getByLabel('Worth ₹')).toHaveCount(0);
  await expect(section.getByRole('button', { name: 'Remove' })).toHaveCount(0);
  await page.screenshot({ path: info.outputPath('closed-asset.png'), fullPage: true });

  await api.patch(`accounts/${id}`, { name, closed: false });
  await page.reload();
  await section.getByRole('button', { name: 'Remove' }).click();
  await expect(section.getByText('First value')).toHaveCount(0);
  expect(await worth()).toBe(6000);
});
