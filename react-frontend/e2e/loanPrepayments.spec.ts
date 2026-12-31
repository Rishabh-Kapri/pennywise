import { expect, test } from '@playwright/test';

// Real API + PostgreSQL. Extra payments reduce principal from their own day.
test('a prepayment shortens the loan or lowers its EMI', async ({ page }) => {
  await page.goto('/login');
  const loginResponse = page.waitForResponse((r) => r.url().endsWith('/api/auth/demo') && r.request().method() === 'POST');
  await page.getByRole('button', { name: 'Try Demo' }).click();
  const login = await (await loginResponse).json();
  await expect(page.getByRole('button', { name: 'Select active budget' })).toHaveText('Demo Budget');
  const auth = { Authorization: `Bearer ${login.accessToken}` };
  const budgets = await (await page.request.get('/api/budgets', { headers: auth })).json();
  const headers = { ...auth, 'X-Budget-ID': budgets.find((b: { name: string }) => b.name === 'Demo Budget').id };
  const get = async (path: string) => (await page.request.get(`/api/${path}`, { headers })).json();
  const post = async (path: string, data: unknown) => {
    const response = await page.request.post(`/api/${path}`, { headers, data });
    expect(response.ok(), `${path}: ${await response.text()}`).toBeTruthy();
    return response.json();
  };
  const now = new Date();
  const day = (back: number, date = 1) =>
    new Date(Date.UTC(now.getFullYear(), now.getMonth() - back, date)).toISOString().slice(0, 10);
  const suffix = Date.now();
  const loan = async (name: string, originalBalance: number, monthlyPayment: number) => {
    const account = await post('accounts', { name: `${name} ${suffix}`, type: 'loan', balance: 0 });
    await post('loan-metadata', {
      accountId: account.id, interestRate: 12, originalBalance, monthlyPayment, loanStartDate: day(6), firstPaymentDate: day(5),
    });
    return account.id as string;
  };
  const home = await loan('Prepaid home', 100000, 3000);
  const topUp = await loan('Prepaid top-up', 50000, 2000);
  const all = await get('accounts');
  const checking = all.find((a: { name: string }) => a.name === 'HDFC Checking');
  const payeeId = all.find((a: { id: string }) => a.id === home).transferPayeeId;
  const pay = (date: string, amount: number) =>
    post('transactions', { date, accountId: checking.id, payeeId, amount: -amount, note: 'Loan' });
  const month = async (id: string, back: number) =>
    (await get(`reports/loans?accountIds=${id}`))[0].months.find((m: { month: string }) => m.month === day(back).slice(0, 7));

  await pay(day(3), 3000);
  await pay(day(3, 21), 20000);
  await pay(day(2), 3000);
  const before = await month(home, 2);

  await page.goto(`/settings?section=loans&account=${home}`);
  const section = page.getByRole('region', { name: 'Prepayments' });
  await expect(section.getByText('Looks like an extra payment')).toHaveCount(1);
  await section.getByRole('button', { name: 'Check' }).click();
  await expect(section.getByLabel('Prepaid ₹')).toHaveValue('20000');
  await expect(section.getByText(/^About \d+ fewer EMIs\.$/)).toBeVisible();
  await page.screenshot({ path: 'test-results/prepayment-term.png' });
  await section.getByRole('button', { name: 'Save prepayment' }).click();
  await expect(section.getByText('Shorter term', { exact: true })).toBeVisible();
  const after = await month(home, 2);
  const days = new Date(Date.UTC(now.getFullYear(), now.getMonth() - 2, 0)).getUTCDate();
  expect(after.interest - before.interest).toBeCloseTo(20000 * 0.01 * (20 / days), 2);
  expect((await month(home, 3)).prepayment).toBe(20000);

  await section.getByRole('button', { name: 'Edit' }).click();
  await section.getByLabel('Lower EMI, same end date').check();
  await expect(section.getByLabel('New EMI ₹')).not.toHaveValue('');
  await expect(section.getByLabel('From')).toHaveValue(day(2));
  await page.screenshot({ path: 'test-results/prepayment-emi.png' });
  await section.getByLabel('New EMI ₹').fill('2350');
  await section.getByLabel('From').fill(day(1));
  await section.getByRole('button', { name: 'Save prepayment' }).click();
  await expect(section.getByText(/EMI ₹2,350 from/)).toBeVisible();
  const terms = page.getByRole('region', { name: 'Rate and EMI history' });
  await expect(terms.getByRole('cell', { name: '₹2,350' })).toBeVisible();

  // Linked: the whole debit prepays the other loan.
  await post('loan-metadata/links', {
    kind: 'link', sourceId: home, effectiveOn: day(1), revision: (await get('loan-metadata/links')).revision,
    parts: [{ accountId: home, amount: 0, rate: 0 }, { accountId: topUp, amount: 0, rate: 0 }],
  });
  await pay(day(1), 4350);
  await pay(day(1, 3), 10000);
  await page.reload();
  await page.getByRole('button', { name: "It's a prepayment" }).click();
  const marking = page.getByRole('region', { name: 'Mark a prepayment' });
  await marking.getByRole('combobox', { name: /^Loan/ }).selectOption(topUp);
  await page.screenshot({ path: 'test-results/prepayment-linked.png' });
  await marking.getByRole('button', { name: 'Save prepayment' }).click();
  // The form closes once the save has gone through.
  await expect(marking).toBeHidden();
  await expect(page.getByRole('status')).toBeHidden();
  expect(await month(topUp, 1)).toMatchObject({ payment: 12000, prepayment: 10000 });
  expect(await month(home, 1)).toMatchObject({ payment: 2350, prepayment: 0 });

  await section.getByRole('button', { name: 'Unmark' }).click();
  await expect(terms.getByRole('cell', { name: '₹2,350' })).toBeHidden();
  await page.setViewportSize({ width: 390, height: 844 });
  await section.scrollIntoViewIfNeeded();
  await page.screenshot({ path: 'test-results/prepayment-phone.png' });
});
