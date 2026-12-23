import { expect, test } from '@playwright/test';

// Real API + PostgreSQL. One bank debit pays two loans; a different total waits for review.
test('a dated rate change, a combined EMI and a lender check', async ({ page }) => {
  await page.goto('/login');
  const loginResponse = page.waitForResponse((r) => r.url().endsWith('/api/auth/demo') && r.request().method() === 'POST');
  await page.getByRole('button', { name: 'Try Demo' }).click();
  const login = await (await loginResponse).json();
  await expect(page.getByRole('button', { name: 'Select active budget' })).toHaveText('Demo Budget');
  const auth = { Authorization: `Bearer ${login.accessToken}` };
  const budgets = await (await page.request.get('/api/budgets', { headers: auth })).json();
  const headers = { ...auth, 'X-Budget-ID': budgets.find((b: { name: string }) => b.name === 'Demo Budget').id };
  const post = async (path: string, data: unknown) => {
    const response = await page.request.post(`/api/${path}`, { headers, data });
    expect(response.ok(), `${path}: ${await response.text()}`).toBeTruthy();
    return response.json();
  };
  const accounts = async () => (await page.request.get('/api/accounts', { headers })).json();
  const history = async (id: string) =>
    (await (await page.request.get(`/api/reports/loans?accountIds=${id}`, { headers })).json())[0];

  const now = new Date();
  const day = (back: number) =>
    new Date(Date.UTC(now.getFullYear(), now.getMonth() - back, 1)).toISOString().slice(0, 10);
  const suffix = Date.now();
  const loan = async (name: string, originalBalance: number, monthlyPayment: number) => {
    const account = await post('accounts', { name: `${name} ${suffix}`, type: 'loan', balance: 0 });
    await post('loan-metadata', {
      accountId: account.id, interestRate: 12, originalBalance, monthlyPayment, loanStartDate: day(4), firstPaymentDate: day(3),
    });
    return account.id as string;
  };
  const home = await loan('Home', 100000, 3000);
  const topUp = await loan('Top-up', 50000, 2000);

  const all = await accounts();
  const checking = all.find((a: { name: string }) => a.name === 'HDFC Checking');
  const payeeId = all.find((a: { id: string }) => a.id === home).transferPayeeId;
  for (const [back, amount] of [[2, -5000], [1, -5100]]) {
    await post('transactions', { date: day(back), accountId: checking.id, payeeId, amount, note: 'Combined EMI' });
  }
  const bank = (await accounts()).find((a: { id: string }) => a.id === checking.id).balance;

  await page.goto(`/settings?section=loans&account=${home}`);
  const terms = page.getByRole('region', { name: 'Rate and EMI history' });
  const before = await history(home);
  await terms.getByRole('button', { name: 'Add a change' }).click();
  await terms.getByLabel('Effective from').fill(day(2));
  await terms.getByLabel('Annual rate %').fill('24');
  await terms.getByRole('button', { name: 'Save change' }).click();
  await expect(terms.getByText('24%')).toBeVisible();
  const after = await history(home);
  expect(after.months.slice(0, 3)).toEqual(before.months.slice(0, 3));
  expect(after.months[3].interest).toBeGreaterThan(before.months[3].interest * 1.5);

  const linked = page.getByRole('region', { name: 'Combined EMI' });
  await linked.getByRole('button', { name: 'Link another loan' }).click();
  await linked.getByLabel('Second loan').selectOption(topUp);
  await expect(linked.getByText('= ₹5,000')).toBeVisible();
  await terms.scrollIntoViewIfNeeded();
  await page.screenshot({ path: 'test-results/loans-draft.png' });
  await linked.getByRole('button', { name: 'Link loans' }).click();

  await expect(page.getByRole('status')).toContainText('1 payment');
  const month = async (id: string, back: number) =>
    (await history(id)).months.find((m: { month: string }) => m.month === day(back).slice(0, 7));
  expect((await month(home, 2)).payment).toBe(3000);
  expect((await month(topUp, 2)).payment).toBe(2000);
  // Assumed before the first recorded payment; never invented for the one awaiting review.
  expect(await month(home, 3)).toMatchObject({ payment: 3000, assumed: true });
  expect(await month(home, 1)).toMatchObject({ payment: 0, assumed: false });
  await page.screenshot({ path: 'test-results/loans-review.png', fullPage: true });

  const review = page.getByRole('region', { name: 'Payments to check' });
  // One odd payment is a one-off unless told otherwise.
  await expect(review.getByRole('checkbox')).not.toBeChecked();
  await expect(review.getByLabel(/^Home/)).toHaveValue('3100');
  await review.getByLabel(/^Home/).fill('');
  await expect(review.getByRole('button', { name: 'Confirm' })).toBeDisabled();
  await review.getByLabel(/^Home/).fill('3100');
  await review.getByRole('button', { name: 'Confirm' }).click();
  await expect(review).toBeHidden();
  expect((await month(home, 1)).payment).toBe(3100);
  expect((await month(topUp, 1)).payment).toBe(2000);
  expect((await accounts()).find((a: { id: string }) => a.id === checking.id).balance).toBe(bank);

  const lender = page.getByRole('region', { name: 'Check with your lender' });
  const balance = Math.round((await month(home, 1)).balance * 100) / 100;
  for (const [amount, result] of [[balance, 'Matches'], [balance - 500, '₹500 too high']]) {
    await lender.getByLabel('Statement date').fill(day(1));
    await lender.getByLabel('Principal ₹').fill(String(Math.round(Number(amount) * 100) / 100));
    await lender.getByRole('button', { name: 'Compare' }).click();
    await expect(lender.getByText(String(result))).toBeVisible();
  }
  await page.screenshot({ path: 'test-results/loans-check.png' });

  await page.getByRole('button', { name: 'Edit', exact: true }).first().click();
  await page.getByLabel('First EMI on').fill('');
  await expect(page.getByRole('button', { name: 'Save changes' })).toBeDisabled();
  await page.screenshot({ path: 'test-results/loans-edit.png' });
  await page.getByRole('button', { name: 'Cancel' }).click();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: 'test-results/loans-phone.png', fullPage: true });
});
