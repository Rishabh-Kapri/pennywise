import { expect, test } from '@playwright/test';

// Real API + PostgreSQL. Undo restores a transaction, so the app must refetch balances without a page reload.
test('undoing a transaction reloads account balances and transactions', async ({ page }) => {
  await page.goto('/login');
  const loginResponse = page.waitForResponse((r) => r.url().endsWith('/api/auth/demo') && r.request().method() === 'POST');
  await page.getByRole('button', { name: 'Try Demo' }).click();
  const login = await (await loginResponse).json();
  await expect(page.getByRole('button', { name: 'Select active budget' })).toHaveText('Demo Budget');
  const auth = { Authorization: `Bearer ${login.accessToken}` };
  const budgets = await (await page.request.get('/api/budgets', { headers: auth })).json();
  const headers = { ...auth, 'X-Budget-ID': budgets.find((b: { name: string }) => b.name === 'Demo Budget').id };
  const get = async (path: string) => (await page.request.get(`/api/${path}`, { headers })).json();
  const account = (await get('accounts')).find((a: { name: string }) => a.name === 'HDFC Checking');
  const payee = (await get('payees')).find((p: { name: string }) => p.name === 'BigBasket');
  const category = (await get('categories')).find((c: { name: string }) => /grocer/i.test(c.name));

  const created = await page.request.post('/api/transactions', {
    headers,
    data: {
      accountId: account.id, payeeId: payee.id, categoryId: category.id, amount: -4321,
      date: new Date().toISOString().slice(0, 10), note: `Undo ${Date.now()}`,
    },
  });
  expect(created.ok(), await created.text()).toBeTruthy();

  // Load the app with the transaction in the balance, then stay in it: a reload would hide a stale store.
  await page.goto('/budget');
  await page.getByRole('button', { name: 'History' }).click();
  await page.getByRole('button', { name: 'Preview undo' }).first().click();
  const reloaded = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/accounts' && r.request().method() === 'GET');
  const relisted = page.waitForResponse((r) => new URL(r.url()).pathname === '/api/transactions/normalized');
  await page.getByRole('button', { name: 'Confirm undo' }).click();
  const shown = (await (await reloaded).json()).find((a: { id: string }) => a.id === account.id);
  expect(shown.balance).toBeCloseTo(account.balance, 2);
  expect(JSON.stringify(await (await relisted).json())).not.toContain('"amount":-4321');
});
