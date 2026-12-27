import { expect, test, type Page } from '@playwright/test';
import { day, demo } from './support';

// The demo stack imports no bank messages, so nothing is learned there: cipher's
// answers are stand-ins. Saving the payment goes to the real API.
const changes = async (page: Page, url: string, answer: (method: string) => unknown) => {
  const seen: unknown[] = [];
  await page.route(url, (route) => {
    const request = route.request();
    if (request.method() !== 'GET') seen.push([request.method(), request.url().split('/api/')[1], request.postDataJSON()]);
    return route.fulfill({ json: answer(request.method()) });
  });
  return seen;
};

test('filing a payment somewhere new asks what it means for the next one', async ({ page }) => {
  const api = await demo(page);
  const name = `Bazaar ${Date.now()}`;
  const payee = await api.post('payees', { name });
  const [usual, other] = (await api.get('categories')).filter((c: { isSystem?: boolean; hidden?: boolean }) => !c.isSystem && !c.hidden);
  const saved = await api.post('transactions', {
    accountId: api.checking.id, payeeId: payee.id, categoryId: usual.id, date: day(0, new Date().getDate()), amount: -640, note: '',
  });
  const id = saved.id ?? saved[0].id;
  const said = await changes(page, `**/api/memory/payments/${id}`, (method) =>
    method === 'GET' ? { payee: name, usual: usual.name, chosen: other.name } : { ok: true });

  await page.goto(`/transactions/${id}`);
  const card = page.getByRole('region', { name: 'What about next time?' });
  const panel = page.getByRole('complementary').first();
  const refile = async (from: string, to: string) => {
    await panel.getByRole('button', { name: from, exact: true }).click();
    await page.getByLabel('Search categories').fill(to);
    await page.getByRole('option', { name: to }).last().click();
    await page.getByRole('button', { name: 'Save', exact: true }).click();
  };
  await refile(usual.name, other.name);
  await expect(card.getByText(`${name} usually goes in ${usual.name}. You put this one in ${other.name}.`)).toBeVisible();
  await page.screenshot({ path: 'test-results/payment-question.png' });
  await card.getByRole('button', { name: 'Just this once' }).click();
  await expect(card).toHaveCount(0);
  await expect(page.getByText(`${name} still goes in ${usual.name}.`)).toBeVisible();
  expect(said).toEqual([['PUT', `memory/payments/${id}`, { applies: 'once' }]]);
});

test('what Pennywise learned can be searched, corrected and forgotten', async ({ page }) => {
  const api = await demo(page);
  const [shopping, food] = (await api.get('categories')).filter((c: { isSystem?: boolean; hidden?: boolean }) => !c.isSystem && !c.hidden);
  const place = (c: { id: string; name: string }, answers: number) => ({ categoryId: c.id, name: c.name, answers });
  const base = { private: false, updatedAt: '2026-12-01T00:00:00Z' };
  let learned = [
    { ...base, id: 'm1', kind: 'merchant', name: 'Amazon', merchant: 'AMAZON PAY INDIA', state: 'settled', places: [place(shopping, 4)] },
    { ...base, id: 'm2', kind: 'merchant', name: 'Zepto', merchant: 'ZEPTO', state: 'open', places: [place(food, 2), place(shopping, 1)] },
    { ...base, id: 'm3', kind: 'merchant', name: 'Paytm', merchant: 'PAYTM', state: 'depends', places: [] },
    { ...base, id: 'c1', kind: 'category', name: 'desk lamp', state: 'settled', places: [place(shopping, 1)], private: true },
  ];
  const asked = await changes(page, '**/api/memory{,/*}', (method) => {
    if (method === 'DELETE') learned = learned.filter((l) => l.id !== 'c1');
    return method === 'GET' ? learned : { ok: true };
  });

  await page.goto('/settings?section=memory');
  const paid = page.getByRole('region', { name: 'Who you pay' }).getByRole('listitem');
  await expect(paid).toHaveCount(3);
  await expect(paid.nth(0)).toContainText(`Not settled: ${food.name} or ${shopping.name}`); // unsettled first
  await expect(paid.nth(1)).toContainText('AMAZON PAY INDIA at the bank · from 4 choices');
  await expect(paid.nth(2)).toContainText('Depends on the payment');

  await page.getByRole('button', { name: 'Change Amazon' }).click();
  await page.screenshot({ path: 'test-results/learned.png', fullPage: true });
  await paid.nth(1).getByRole('button', { name: shopping.name }).click();
  await page.getByLabel('Search categories').fill(food.name);
  await page.getByRole('option', { name: food.name }).last().click();
  await expect(page.getByRole('button', { name: 'Change Amazon' })).toBeVisible();
  await page.getByRole('button', { name: 'Change Amazon' }).click();
  await paid.nth(1).getByRole('button', { name: 'It depends' }).click();
  await expect(page.getByRole('button', { name: 'Change Amazon' })).toBeVisible();

  await page.getByLabel('Search what Pennywise learned').fill('lamp');
  await expect(page.getByRole('listitem').filter({ hasText: 'desk lamp' })).toContainText('only you see this');
  await expect(page.getByRole('region', { name: 'Who you pay' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Change desk lamp' }).click();
  await page.getByRole('button', { name: 'Forget', exact: true }).click();
  await page.getByRole('button', { name: 'Forget', exact: true }).click();
  await expect(page.getByText('Nothing matches “lamp”.')).toBeVisible();
  expect(asked).toEqual([
    ['PUT', 'memory/m1', { categoryId: food.id }],
    ['PUT', 'memory/m1', { categoryId: null }],
    ['DELETE', 'memory/c1', null],
  ]);
});
