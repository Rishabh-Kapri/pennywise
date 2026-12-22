import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('linked loans separate, then one is settled and reopened', async ({ page }) => {
  const api = await demo(page);
  const suffix = Date.now();
  const loan = async (name: string, originalBalance: number, monthlyPayment: number) => {
    const account = await api.post('accounts', { name: `${name} ${suffix}`, type: 'loan', balance: 0 });
    await api.post('loan-metadata', {
      accountId: account.id, interestRate: 12, originalBalance, monthlyPayment, loanStartDate: day(5), firstPaymentDate: day(4),
    });
    return account.id as string;
  };
  const home = await loan('Settle home', 100000, 3000);
  const topUp = await loan('Settle top-up', 20000, 2000);
  const payeeId = (await api.get('accounts')).find((a: { id: string }) => a.id === home).transferPayeeId;
  const pay = (date: string, amount: number) =>
    api.post('transactions', { date, accountId: api.checking.id, payeeId, amount: -amount, note: 'EMI' });
  const month = async (id: string, back: number) =>
    (await api.get(`reports/loans?accountIds=${id}`))[0].months.find((m: { month: string }) => m.month === day(back).slice(0, 7));
  await api.post('loan-metadata/links', {
    kind: 'link', sourceId: home, effectiveOn: day(4), revision: (await api.get('loan-metadata/links')).revision,
    parts: [{ accountId: home, amount: 0, rate: 0 }, { accountId: topUp, amount: 0, rate: 0 }],
  });
  await pay(day(3), 5000);
  await pay(day(2), 5000);
  await pay(day(1), 3000);
  await page.goto(`/settings?section=loans&account=${home}`);
  const linked = page.getByRole('region', { name: 'Combined EMI' });
  await expect(page.getByRole('status')).toContainText('1 payment');
  await linked.getByRole('button', { name: 'Stop combining' }).click();
  await linked.getByLabel('Paid separately from').fill(day(1));
  await page.screenshot({ path: 'test-results/loan-unlink.png' });
  await linked.getByRole('button', { name: 'Unlink loans' }).click();
  await expect(page.getByRole('status')).toBeHidden();
  expect((await month(topUp, 2)).payment).toBe(2000);
  expect((await month(topUp, 1)).payment).toBe(0);
  expect((await month(home, 1)).payment).toBe(3000);

  await page.goto(`/settings?section=loans&account=${topUp}`);
  const section = page.getByRole('region', { name: 'Settlement' });
  await section.getByRole('button', { name: 'Settle' }).click();
  await section.getByLabel('Settled on').fill(day(1, 10));
  await section.getByLabel('Principal ₹').fill('15000');
  await section.getByLabel('Charges ₹').fill('250');
  await section.getByLabel('Lender reference').fill('NOC-42');
  await expect(section.getByText(/Total ₹15,250\. Pennywise had/)).toBeVisible();
  await page.screenshot({ path: 'test-results/loan-settle.png' });
  await section.getByRole('button', { name: 'Settle loan' }).click();
  await expect(section.getByText('NOC-42')).toBeVisible();
  await expect(page.getByText('Settled · 1')).toBeVisible();
  await page.screenshot({ path: 'test-results/loan-settled.png', fullPage: true });
  expect((await month(topUp, 1)).balance).toBe(0);
  await section.getByRole('button', { name: 'Reopen loan' }).click();
  await expect(section.getByRole('button', { name: 'Settle' })).toBeVisible();
  expect((await month(topUp, 0)).balance).toBeGreaterThan(10000);
});
