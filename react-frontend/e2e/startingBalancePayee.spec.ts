import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('the starting balance payee cannot be merged, deleted or given rules', async ({ page }) => {
  const api = await demo(page);
  const month = day(11).slice(0, 7);
  const totals = async () => {
    const r = await api.get(`reports/cashflow?startMonth=${month}&endMonth=${month}`);
    return { opening: r.openingBalances?.[month] ?? 0, income: r.income.totals[month] };
  };
  const before = await totals();
  expect(before.opening).toBeGreaterThan(0);

  const starting = (await api.get('payees')).find((p: { name: string }) => p.name === 'Starting Balance');
  const name = `Starting Balance ${Date.now()}`;
  const other = await api.post('payees', { name });

  // Refused whichever side it is on, and nothing moves.
  const refused = [
    ['POST', 'payees/merge', { targetId: other.id, sourceIds: [starting.id] }],
    ['POST', 'payees/merge', { targetId: starting.id, sourceIds: [other.id] }],
    ['DELETE', `payees/${starting.id}`, undefined],
    ['POST', `payees/${starting.id}/rules`, { matchString: 'SAMPLE CREDIT', matchType: 'EXACT' }],
  ] as const;
  for (const [method, path, data] of refused) {
    const answer = await api.send(method, path, data);
    expect(answer.status(), `${method} ${path}`).toBe(400);
    expect((await answer.json()).error).toContain('starting balance payee');
  }
  expect(await totals()).toEqual(before);
  const live = (await api.get('payees')).map((p: { id: string }) => p.id);
  expect(live).toEqual(expect.arrayContaining([starting.id, other.id]));

  // The page doesn't offer it either.
  await page.goto('/payees');
  await page.getByPlaceholder('Search payees and their bank strings').fill('Starting Balance');
  await expect(page.getByRole('checkbox', { name: `Select ${name}`, exact: true })).toBeAttached();
  await expect(page.getByRole('checkbox', { name: 'Select Starting Balance', exact: true })).toHaveCount(0);

  await page.getByRole('option', { name: 'Starting Balance' }).first().click();
  await expect(page.getByText('It can’t be merged, deleted or given rules.')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Merge' })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Delete payee' })).toHaveCount(0);

  await page.getByRole('option', { name }).click();
  await page.getByRole('button', { name: 'Merge' }).click();
  await page.getByPlaceholder('Search payees', { exact: true }).fill('Starting');
  await expect(page.getByText('No other payees')).toBeVisible();

  expect((await api.send('DELETE', `payees/${other.id}`)).ok()).toBeTruthy();
});
