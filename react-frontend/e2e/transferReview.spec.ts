import { expect, test } from '@playwright/test';
import { day, demo } from './support';

const stamp = () => String(Date.now()).slice(-7);

for (const action of ['link', 'separate']) {
  test(`transfer review: ${action} keeps the spending of an account that started earlier`, async ({ page }) => {
    const api = await demo(page);
    const groceries = (await api.get('categories')).find((c: { name: string }) => c.name === 'Groceries');
    const category = await api.post('categories', { name: 'Household cash ' + stamp(), categoryGroupId: groceries.categoryGroupId });
    const wallet = (name: string, start: number) =>
      api.post('accounts', { name: `${name} ${stamp()}`, type: 'checking', budgetStartDate: day(1, start), budgetOpeningBalance: 2000 });
    const add = async (accountId: string, name: string, amount: number, date: string, categoryId?: string) => {
      const payee = await api.post('payees', { name: `${name} ${stamp()}` });
      const txn = await api.post('transactions', { accountId, payeeId: payee.id, amount, date, categoryId });
      return (txn.id ?? txn[0].id) as string;
    };
    const amount = (70000 + (Date.now() % 10000)) / 100;
    const debit = await add((await wallet('Old wallet', 1)).id, 'Cash withdrawal', -amount, day(1, 7), category.id);
    const credit = await add((await wallet('New wallet', 15)).id, 'Deposit', amount, day(1, 8));

    type Pair = { debit: { id: string }; credit: { id: string } };
    const candidate = async () =>
      ((await api.get('audit/transfer-candidates')) ?? []).find((p: Pair) => p.debit.id === debit && p.credit.id === credit);
    const month = 'planning/months/' + day(1).slice(0, 7);
    const spent = async () => (await api.get(month)).lines.find((l: { id: string }) => l.id === category.id)?.spent;

    const pair = await candidate();
    expect(pair).toBeTruthy();
    expect(await spent()).toBe(amount);
    await api.post('audit/transfer-candidates', { pair, action });
    expect(await candidate()).toBeUndefined();
    expect(await spent()).toBe(amount);

    const saved = (await api.get('transactions/normalized?id=' + debit)).data[0];
    if (action === 'link') {
      expect(saved.transferTransactionId).toBe(credit);
      expect(saved.categoryId).toBeFalsy();
    } else {
      expect(saved.categoryId).toBe(category.id);
    }
    const listed = (await api.get(`${month}/categories/${category.id}`)).transactions;
    expect(listed.map((t: { id: string }) => t.id)).toContain(debit);
  });
}

test('confirming a transfer confirms one side, once', async ({ page }) => {
  const api = await demo(page);
  const account = await api.post('accounts', { name: 'Coins ' + stamp(), type: 'checking' });
  const checking = (await api.get('accounts')).find((a: { id: string }) => a.id === api.checking.id);
  const txn = await api.post('transactions', { accountId: account.id, payeeId: checking.transferPayeeId, date: day(0), amount: -321 });
  const id = txn.id ?? txn[0].id;
  const path = 'audit/transfers/' + id;
  type Entry = { id: string; version: number; confirmation: string };
  const entries = async (): Promise<Entry[]> => (await api.get(path)).entries;

  const mine = (await entries()).find((e) => e.id === id)!;
  expect(mine.confirmation).toBe('PENDING');
  await api.post(path, { version: mine.version });
  const after = await entries();
  expect(after.find((e) => e.id === id)?.confirmation).toBe('MANUAL');
  expect(after.find((e) => e.id !== id)?.confirmation).toBe('PENDING');
  expect((await api.send('POST', path, { version: mine.version })).status()).toBe(409);
});
