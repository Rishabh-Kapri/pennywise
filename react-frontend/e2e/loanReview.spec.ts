import { expect, test } from '@playwright/test';

// Real API + PostgreSQL. The bank's EMI differs from the one entered, and it took
// interest for the days before the first EMI. Two answers settle every payment.
test('payments that match no EMI are confirmed together', async ({ page }) => {
  await page.goto('/login');
  const loginResponse = page.waitForResponse((r) => r.url().endsWith('/api/auth/demo') && r.request().method() === 'POST');
  await page.getByRole('button', { name: 'Try Demo' }).click();
  const login = await (await loginResponse).json();
  await expect(page.getByRole('button', { name: 'Select active budget' })).toHaveText('Demo Budget');
  const auth = { Authorization: `Bearer ${login.accessToken}` };
  const budgets = await (await page.request.get('/api/budgets', { headers: auth })).json();
  const headers = { ...auth, 'X-Budget-ID': budgets.find((b: { name: string }) => b.name === 'Demo Budget').id };
  const send = async (path: string, data: unknown, status = 200) => {
    const response = await page.request.post(`/api/${path}`, { headers, data });
    if (status === 200) expect(response.ok(), `${path}: ${await response.text()}`).toBeTruthy();
    else expect(response.status()).toBe(status);
    return response.json();
  };
  const get = async (path: string) => (await page.request.get(`/api/${path}`, { headers })).json();

  const now = new Date();
  const day = (back: number, date: number) =>
    new Date(Date.UTC(now.getFullYear(), now.getMonth() - back, date)).toISOString().slice(0, 10);
  const suffix = Date.now();
  const loan = async (name: string, originalBalance: number, monthlyPayment: number) => {
    const account = await send('accounts', { name: `${name} ${suffix}`, type: 'loan', balance: 0 });
    await send('loan-metadata', {
      accountId: account.id, interestRate: 9, originalBalance, monthlyPayment,
      loanStartDate: day(13, 22), firstPaymentDate: day(11, 10),
    });
    return account.id as string;
  };
  const home = await loan('House', 4000000, 36000);
  const topUp = await loan('Extra', 1000000, 9000);
  await send('loan-metadata/links', {
    kind: 'link', revision: (await get('loan-metadata/links')).revision, sourceId: home, effectiveOn: day(13, 22),
    parts: [home, topUp].map((accountId) => ({ accountId, amount: 0, rate: 0 })),
  });
  const accounts = await get('accounts');
  const accountId = accounts.find((a: { name: string }) => a.name === 'HDFC Checking').id;
  const payeeId = accounts.find((a: { id: string }) => a.id === home).transferPayeeId;
  // From the 22nd to the 10th, a day off from Pennywise's own count.
  const days = (Date.parse(day(12, 10)) - Date.parse(day(13, 22))) / 86400000;
  const interest = Math.round(((5000000 * 0.09) / 365) * (days + 1) * 100) / 100;
  await send('transactions', { date: day(12, 10), accountId, payeeId, amount: -interest });
  for (let back = 11; back >= 2; back--) await send('transactions', { date: day(back, 10), accountId, payeeId, amount: -45512.37 });

  const months = async (id: string) => (await get(`reports/loans?accountIds=${id}`))[0].months;
  await page.goto(`/settings?section=loans&account=${home}`);
  const card = page.getByRole('region', { name: 'Payments to check' });
  await expect(card.getByRole('status')).toContainText("11 payments aren't counted");
  const emi = card.getByRole('listitem', { name: '10 payments of ₹45,512.37' });
  const early = card.getByRole('listitem', { name: /^1 payment of/ });
  await expect(early).toContainText('Interest from the disbursal to the first EMI');
  await expect(emi.getByLabel(/^House/)).toHaveValue('36512.37');
  await page.screenshot({ path: 'test-results/loan-review.png', fullPage: true });

  // Typing one share fills the other.
  await emi.getByLabel(/^House/).fill('36400.37');
  await expect(emi.getByLabel(/^Extra/)).toHaveValue('9112');
  await expect(emi.getByRole('checkbox')).toBeChecked();

  // A split that doesn't add up saves nothing, not even the valid one beside it.
  const { revision, reviews } = await get('loan-metadata/links');
  const mine = reviews.filter((r: { sourceId: string }) => r.sourceId === home);
  const wrong = { ...mine[0], continue: true, parts: mine[0].parts.map((p: object) => ({ ...p, amount: 1 })) };
  await send('loan-metadata/links/review', { revision, decisions: [mine[1], wrong] }, 400);
  await send('loan-metadata/links/review', { revision: revision - 1, decisions: [mine[1]] }, 409);
  await expect(card.getByRole('status')).toContainText('11 payments');
  expect((await get('loan-metadata/links')).revision).toBe(revision);

  await card.getByRole('button', { name: 'Confirm all 11' }).click();
  await expect(card).toBeHidden();
  const [house, extra] = [await months(home), await months(topUp)];
  // The early charge is all interest: principal starts to fall with the first EMI.
  expect(house[1]).toMatchObject({ balance: 4000000, principal: 0, assumed: false });
  expect(extra[1].balance).toBe(1000000);
  expect(house[1].interest + extra[1].interest).toBeCloseTo(interest, 2);
  expect(house[2].balance).toBeCloseTo(4000000 * 1.0075 - 36400.37, 2);

  // The next payment of this amount needs no review.
  await send('transactions', { date: day(1, 10), accountId, payeeId, amount: -45512.37 });
  const links = await get('loan-metadata/links');
  expect(links.reviews.filter((r: { sourceId: string }) => r.sourceId === home)).toEqual([]);
  expect((await months(topUp))[12].payment).toBeCloseTo(9112, 2);

  await page.reload();
  await expect(page.getByRole('progressbar', { name: 'Principal repaid' })).toBeVisible();
  await page.waitForTimeout(500);
  await page.screenshot({ path: 'test-results/loan-page.png', fullPage: true });
  await page.getByRole('button', { name: 'Try paying more' }).click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await page.screenshot({ path: 'test-results/loan-simulator.png' });
  await page.keyboard.press('Escape');
});
