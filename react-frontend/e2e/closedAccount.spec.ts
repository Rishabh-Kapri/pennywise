import { expect, test, type Page } from '@playwright/test';
import { day, demo } from './support';

type Api = Awaited<ReturnType<typeof demo>>;
type Account = { id: string; name: string; closed: boolean; balance: number; transferPayeeId: string };

const unique = (name: string) => `${name} ${String(Date.now()).slice(-6)}`;
const accountNow = async (api: Api, id: string): Promise<Account> => {
  const found = (await api.get('accounts')).find((a: Account) => a.id === id);
  return { ...found, balance: found.balance ?? 0 }; // the API leaves out a zero
};

async function answerTo(api: Api, method: string, path: string, data: unknown) {
  const answer = await api.send(method, path, data);
  return { status: answer.status(), text: await answer.text() };
}

async function wallet(api: Api, name: string) {
  const { id } = await api.post('accounts', { name: unique(name), type: 'checking' });
  return accountNow(api, id);
}

async function close(api: Api, account: Account) {
  const { status, text } = await answerTo(api, 'PATCH', `accounts/${account.id}`, { name: account.name, closed: true });
  expect(status, text).toBe(200);
}

const historyOf = async (api: Api, account: Account) =>
  (await api.get(`transactions/normalized?accountId=${account.id}`)).data;

async function openAddExpense(page: Page) {
  await page.goto('/transactions');
  await page.getByRole('button', { name: 'Add Expense' }).click();
  await page.getByLabel('Amount spent').fill('500');
}

test('the payee picker offers transfers only to open accounts', async ({ page }, info) => {
  const api = await demo(page);
  const open = await wallet(api, 'Everyday wallet');
  const closed = await wallet(api, 'Retired wallet');
  await close(api, closed);

  await openAddExpense(page);
  const payee = page.getByPlaceholder('Select payee');
  await payee.fill(open.name);
  await expect(page.getByRole('option', { name: `Transfer : ${open.name}` })).toBeVisible();
  await payee.fill(closed.name);
  await page.screenshot({ path: info.outputPath('payee-picker.png') });
  await expect(page.getByText('No payees found')).toBeVisible();
  await expect(page.getByRole('option', { name: `Transfer : ${closed.name}` })).toHaveCount(0);
});

test('the API puts no new money into a closed account', async ({ page }) => {
  const api = await demo(page);
  const open = await wallet(api, 'Everyday wallet');
  const closed = await wallet(api, 'Retired wallet');
  const shop = await api.post('payees', { name: unique('Corner shop') });
  const body = (patch: object) => ({
    budgetId: api.budgetId, date: day(0), accountId: open.id, payeeId: shop.id, amount: -300, ...patch,
  });

  // History that adds up to zero, so the account can close.
  const [spent] = await api.post('transactions', body({ accountId: closed.id }));
  const [moved] = await api.post('transactions', body({ payeeId: closed.transferPayeeId }));
  const [elsewhere] = await api.post('transactions', body({}));
  await close(api, closed);
  const before = await accountNow(api, open.id);

  const attempts: [string, string, string, object][] = [
    ['an expense in it', 'POST', 'transactions', body({ accountId: closed.id, amount: -250 })],
    ['a transfer into it', 'POST', 'transactions', body({ payeeId: closed.transferPayeeId })],
    ['a transfer out of it', 'POST', 'transactions', body({ accountId: closed.id, payeeId: open.transferPayeeId })],
    ['moving a payment to it', 'PATCH', `transactions/${elsewhere.id}`, body({ accountId: closed.id })],
    ['turning a payment into a transfer to it', 'PATCH', `transactions/${elsewhere.id}`, body({ payeeId: closed.transferPayeeId })],
    ['a new amount on its history', 'PATCH', `transactions/${spent.id}`, body({ accountId: closed.id, amount: -400 })],
    ['a new amount on the open side of its transfer', 'PATCH', `transactions/${moved.id}`, body({ payeeId: closed.transferPayeeId, amount: -400 })],
    ['a recurring transfer to it', 'POST', 'recurring-transactions', {
      name: 'Top up', accountId: open.id, payeeId: closed.transferPayeeId, amount: -300, frequency: 'MONTHLY', intervalCount: 1, nextDate: day(-1),
    }],
  ];
  for (const [what, method, path, data] of attempts) {
    const { status, text } = await answerTo(api, method, path, data);
    console.log(`${status} ${what}: ${text.slice(0, 120)}`);
    expect.soft(status, what).toBe(400);
    expect.soft(text, what).toContain(`${closed.name} is closed`);
  }
  const after = await accountNow(api, closed.id);
  const history = await historyOf(api, closed);
  console.log(`closed=${after.closed} balance=${after.balance} transactions=${history.length}`);
  expect.soft(after.balance).toBe(0);
  expect.soft((await accountNow(api, open.id)).balance).toBe(before.balance);
  expect.soft(history).toHaveLength(2);
});

test('the history of a closed account can still be read, annotated and moved out', async ({ page }) => {
  const api = await demo(page);
  const open = await wallet(api, 'Everyday wallet');
  const closed = await wallet(api, 'Retired wallet');
  const shop = await api.post('payees', { name: unique('Corner shop') });
  const spend = { budgetId: api.budgetId, date: day(0), accountId: closed.id, payeeId: shop.id, amount: -300 };
  const transfer = { ...spend, accountId: open.id, payeeId: closed.transferPayeeId };
  const [spent] = await api.post('transactions', spend);
  const [moved] = await api.post('transactions', transfer);
  await close(api, closed);

  for (const [id, data] of [
    [spent.id, { ...spend, note: 'Kept the bill' }],
    [moved.id, { ...transfer, note: 'Topped up' }],
  ] as const) {
    const { status, text } = await answerTo(api, 'PATCH', `transactions/${id}`, data);
    expect(status, text).toBe(200);
  }
  const notes = (await historyOf(api, closed)).map((t: { note: string }) => t.note).sort();
  expect(notes).toEqual(['Kept the bill', 'Topped up']);
  expect((await accountNow(api, closed.id)).balance).toBe(0);

  // The way to repair a payment that is in the wrong account.
  const { status, text } = await answerTo(api, 'PATCH', `transactions/${spent.id}`, { ...spend, accountId: open.id });
  expect(status, text).toBe(200);
});

test('a form left open while the account closes says why it was not saved', async ({ page }, info) => {
  const api = await demo(page);
  const closing = await wallet(api, 'Retired wallet');
  await openAddExpense(page);
  await page.getByPlaceholder('Select payee').fill(closing.name);
  await page.getByRole('option', { name: `Transfer : ${closing.name}` }).click();
  await page.getByPlaceholder('Select account').fill(api.checking.name);
  await page.getByRole('option', { name: api.checking.name }).click();
  await close(api, closing);

  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByText(`${closing.name} is closed`).first()).toBeVisible();
  await page.screenshot({ path: info.outputPath('save-refused.png') });
  expect((await accountNow(api, closing.id)).balance).toBe(0);

  await page.goto(`/accounts?account=${closing.id}`);
  await expect(page.getByRole('heading', { name: closing.name, exact: true })).toBeVisible();
  await page.screenshot({ path: info.outputPath('closed-account.png') });
});
