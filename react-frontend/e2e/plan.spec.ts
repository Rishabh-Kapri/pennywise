import { expect, test } from '@playwright/test';
import { day, demo } from './support';

const word = () => Array.from({ length: 10 }, () => String.fromCharCode(97 + Math.floor(Math.random() * 26))).join('');

test('last month’s overspending can be covered or left to carry over', async ({ page }) => {
  const api = await demo(page);
  const name = word();
  const group = (await api.get('category-groups')).find((g: { isSystem: boolean }) => !g.isSystem);
  await api.post('categories', { name, categoryGroupId: group.id });
  const category = (await api.get('categories')).find((c: { name: string }) => c.name === name);
  const payee = await api.post('payees', { name });
  await api.post('transactions', { accountId: api.checking.id, payeeId: payee.id, date: day(1, 12), amount: -700, categoryId: category.id, note: '' });
  await page.goto('/plan?tab=month');
  const row = page.getByRole('region', { name: 'Ended below zero' }).getByRole('listitem').filter({ hasText: name });
  await expect(row).toBeVisible();
  await page.screenshot({ path: 'test-results/month-review.png', fullPage: true });
  await row.getByRole('button', { name: 'Cover' }).click();
  await expect(row).toBeHidden();
  const line = page.getByRole('button', { name: new RegExp(name) });
  await line.click();
  await expect(page.getByText(/Moved from|Assigned/).first()).toBeVisible();
  await page.screenshot({ path: 'test-results/month-detail.png', fullPage: true });
});

test('an account that runs short before payday is flagged with the reason', async ({ page }) => {
  const api = await demo(page);
  const name = word();
  // Loan tests can leave the shared demo account overdrawn before this payment is due.
  const checking = await api.post('accounts', {
    name: `Forecast ${word()}`, type: 'checking', budgetStartDate: day(1), budgetOpeningBalance: 10000,
  });
  await page.goto('/plan');
  await page.getByRole('combobox', { name: 'Account', exact: true }).selectOption(checking.id);
  await page.getByRole('button', { name: 'Add a one-off payment' }).click();
  await page.getByLabel('What for').fill(name);
  await page.getByLabel('Amount ₹').fill('9000000');
  // Before the salary on the 1st: the list stops at the next money in.
  const now = new Date();
  const monthEnd = new Date(now.getFullYear(), now.getMonth() + 1, 0).getDate();
  await page.getByLabel('When').fill(day(0, Math.min(now.getDate() + 5, monthEnd)));
  await page.getByLabel('Paid from').selectOption(checking.id);
  const balance = (await api.get('accounts')).find((a: { id: string }) => a.id === checking.id).balance;
  await page.getByRole('button', { name: 'Add', exact: true }).click();
  const short = page.getByRole('region', { name: 'Accounts that run short' }).getByRole('listitem').filter({ hasText: checking.name }).first();
  await expect(short).toContainText(/short/);
  await short.getByRole('button', { name: 'What takes it there' }).click();
  await expect(short.getByText(name)).toBeVisible();
  await page.setViewportSize({ width: 1100, height: 2200 });
  await page.screenshot({ path: 'test-results/forecast.png', fullPage: true });
  // Planning it moved no money.
  expect((await api.get('accounts')).find((a: { id: string }) => a.id === checking.id).balance).toBe(balance);
  await page.getByRole('button', { name: `Remove ${name}` }).click();
  await expect(page.getByText(name)).toHaveCount(0);
});

test('an entry dated after the forecast leaves today’s balance and the warning alone', async ({ page }) => {
  const api = await demo(page);
  const name = word();
  const account = await api.post('accounts', { name: `Later ${name}`, type: 'checking', budgetStartDate: day(1), budgetOpeningBalance: 1000 });
  const payee = await api.post('payees', { name });
  const inflow = (await api.get('categories')).find((c: { name: string }) => c.name.startsWith('Inflow:'));
  await api.put(`planning/minimums/${account.id}`, { amount: 2000 });
  const read = async () => (await api.get('planning/forecast?days=30')).accounts.find((a: { id: string }) => a.id === account.id);
  const before = await read();
  expect(before.short.amount).toBe(1000);
  await api.post('transactions', { date: day(-2, 5), accountId: account.id, payeeId: payee.id, categoryId: inflow.id, amount: 9000, note: '' });
  expect(await read()).toEqual(before);
  // The account list still shows everything entered.
  expect((await api.get('accounts')).find((a: { id: string }) => a.id === account.id).balance).toBe(10000);
  await page.goto('/plan');
  await expect(page.getByRole('region', { name: 'Accounts that run short' })).toContainText(account.name);
  // 90 days always reach it.
  await page.getByRole('combobox', { name: 'Account', exact: true }).selectOption(account.id);
  await page.getByText('90 days', { exact: true }).click();
  await expect(page.getByText('already entered')).toBeVisible();
});

test('an emergency fund counts what is saved and sets a target only when approved', async ({ page }) => {
  const api = await demo(page);
  const name = word();
  const group = (await api.get('category-groups')).find((g: { isSystem: boolean }) => !g.isSystem);
  await api.post('categories', { name, categoryGroupId: group.id });
  await page.goto('/plan?tab=goals');
  await page.getByRole('button', { name: 'Add a goal' }).click();
  await page.getByLabel('Name', { exact: true }).fill(`Safety ${name}`);
  await page.getByText('Months of expenses', { exact: true }).click();
  await page.getByLabel('Months to cover').fill('6');
  const year = new Date().getFullYear() + 2;
  await page.getByLabel('By (optional)').selectOption('June');
  await page.getByLabel('By year').selectOption(String(year));
  await page.getByLabel(/^Money for it is set aside in/).selectOption({ label: name });
  await page.setViewportSize({ width: 1100, height: 1400 });
  await page.screenshot({ path: 'test-results/goal-form.png', fullPage: true });
  await page.getByRole('button', { name: 'Save goal' }).click();
  const goal = page.getByRole('list', { name: 'Goals' }).getByRole('listitem').filter({ hasText: `Safety ${name}` }).first();
  await expect(goal).toContainText('0 of 6 months covered');
  await expect(goal).toContainText('Behind');
  const target = async () => (await api.get(`category-groups?month=${year}-01`)).flatMap((g: { categories: { name: string; goal?: { target: number } }[] }) => g.categories).find((c: { name: string }) => c.name === name)?.goal;
  expect(await target()).toBeFalsy();
  await page.screenshot({ path: 'test-results/goals.png', fullPage: true });
  await goal.getByRole('button', { name: 'Set this target' }).click();
  await expect(goal).toContainText('On track');
  expect((await target())!.target).toBeGreaterThan(0);
  await goal.getByRole('button', { name: `Remove Safety ${name}` }).click();
  await goal.getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(page.getByText(`Safety ${name}`)).toHaveCount(0);
});

test('money moved to a tracked account still counts toward its goal', async ({ page }) => {
  const api = await demo(page);
  const name = word();
  const group = (await api.get('category-groups')).find((g: { isSystem: boolean }) => !g.isSystem);
  await api.post('categories', { name, categoryGroupId: group.id });
  const category = (await api.get('category-groups')).flatMap((g: { categories: { id: string; name: string }[] }) => g.categories).find((c: { name: string }) => c.name === name);
  await api.post('accounts', { name: `Fund ${name}`, type: 'asset' });
  const accounts = await api.get('accounts');
  const fund = accounts.find((a: { name: string }) => a.name === `Fund ${name}`);
  const bank = accounts.find((a: { type: string }) => a.type === 'checking');
  const payee = (await api.get('payees')).find((p: { transferAccountId?: string }) => p.transferAccountId === fund.id);
  const today = new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Kolkata' });
  await api.post('transactions', { date: today, amount: -100000, accountId: bank.id, payeeId: payee.id, categoryId: category.id, note: '' });

  await page.setViewportSize({ width: 1100, height: 1500 });
  await page.goto('/plan?tab=goals');
  await page.getByRole('button', { name: 'Add a goal' }).click();
  await page.getByText('Save for something', { exact: true }).click();
  await page.getByLabel('Name', { exact: true }).fill(`Trip ${name}`);
  await page.getByLabel('Description (optional)').fill('Two weeks in spring');
  await page.getByLabel('Amount ₹').fill('400000');
  await page.getByRole('checkbox', { name: new RegExp(`Fund ${name}`) }).check();
  await page.getByLabel(/^Money for it is set aside in/).selectOption({ label: name });
  await page.screenshot({ path: 'test-results/goal-account-form.png', fullPage: true });
  await page.getByRole('button', { name: 'Save goal' }).click();
  const goal = page.getByRole('list', { name: 'Goals' }).getByRole('listitem').filter({ hasText: `Trip ${name}` }).first();
  await expect(goal).toContainText('₹1,00,000 of ₹4,00,000');
  await expect(goal).toContainText('Two weeks in spring');
  await expect(goal).toContainText('25% there');
  await expect(goal).not.toContainText('Spent');
  await page.screenshot({ path: 'test-results/goal-account.png', fullPage: true });

  await page.getByRole('button', { name: 'Add a goal' }).click();
  await expect(page.getByRole('checkbox', { name: new RegExp(`Fund ${name}`) })).toBeDisabled();
  await page.getByRole('button', { name: 'Cancel' }).click();
  // Without its category, a date is enough for a suggested amount, and the
  // category the money came from is already chosen.
  await goal.getByRole('button', { name: `Edit Trip ${name}` }).click();
  await page.getByRole('button', { name: `Remove ${name}`, exact: true }).click();
  await page.getByLabel('By (optional)').selectOption('December');
  await page.getByLabel('By year').selectOption(String(new Date().getFullYear() + 2));
  await page.getByRole('button', { name: 'Save goal' }).click();
  await expect(goal).toContainText(/Set aside ₹[\d,]+ a month in/);
  await expect(goal.getByLabel(`Category for Trip ${name}`)).toHaveValue(category.id);
  await page.screenshot({ path: 'test-results/goal-suggestion.png', fullPage: true });
  await goal.getByRole('button', { name: 'Set this target' }).click();
  await expect(goal).toContainText('On track');
  await goal.getByRole('button', { name: `Remove Trip ${name}` }).click();
  await goal.getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(page.getByText(`Trip ${name}`)).toHaveCount(0);
});

test('health shows seven indicators with what is behind each', async ({ page }) => {
  await demo(page);
  await page.setViewportSize({ width: 1100, height: 1500 });
  await page.goto('/plan?tab=health');
  const tiles = page.getByRole('list', { name: 'Financial health' });
  await expect(tiles.locator(':scope > li')).toHaveCount(7);
  await page.getByRole('button', { name: 'How Savings rate is worked out' }).click();
  await expect(tiles.getByText('Income', { exact: true }).first()).toBeVisible();
  await page.screenshot({ path: 'test-results/health.png', fullPage: true });
});

test('trying out a large purchase changes the projection and nothing else', async ({ page }) => {
  const api = await demo(page);
  const name = word();
  // The system group's timestamps are made up on every read.
  const state = async () =>
    JSON.stringify([await api.get('accounts'), await api.get('category-groups'), await api.get('bills'), await api.get('planning/forecast?days=90')], (key, value) => (/^(created|updated)At$/.test(key) ? undefined : value));
  const before = await state();
  await page.setViewportSize({ width: 1100, height: 1600 });
  await page.goto('/plan?tab=whatif');
  await page.getByRole('button', { name: 'Try something' }).click();
  await page.getByLabel('What if', { exact: true }).fill(name);
  await page.getByLabel('Assumption', { exact: true }).fill('Down payment');
  await page.getByLabel('Amount ₹').fill('200000');
  await page.getByLabel('On', { exact: true }).fill(new Date(Date.now() + 20 * 86400000).toISOString().slice(0, 10));
  await page.getByRole('button', { name: 'Add another' }).click();
  await page.getByLabel('Assumption', { exact: true }).nth(1).fill('Car EMI');
  await page.getByLabel('Amount ₹').nth(1).fill('15000');
  await page.getByLabel('Kind').nth(1).selectOption('cost-monthly');
  await page.getByRole('button', { name: 'Compare', exact: true }).click();
  const result = page.getByRole('region', { name: 'Next to your plan' });
  await expect(result.getByRole('row', { name: /Cash in a year/ })).toBeVisible();
  const [live, changed] = (await result.getByRole('row', { name: /Cash in a year/ }).getByRole('cell').allTextContents()).slice(-2);
  expect(live).not.toBe(changed);
  await page.screenshot({ path: 'test-results/whatif.png', fullPage: true });
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('button', { name: `Open ${name}` })).toBeVisible();
  expect(await state()).toBe(before);
  await page.getByRole('button', { name: `Delete ${name}` }).click();
  await expect(page.getByRole('button', { name: `Open ${name}` })).toHaveCount(0);
});

test('a goal counts what is there today, not what is entered for later', async ({ page }) => {
  const api = await demo(page);
  const [trip, tour] = [word(), word()];
  const pot = await api.post('accounts', { name: `Pot ${trip}`, type: 'savings' });
  const group = (await api.get('category-groups')).find((g: { isSystem: boolean }) => !g.isSystem);
  await api.post('categories', { name: tour, categoryGroupId: group.id });
  const category = (await api.get('categories')).find((c: { name: string }) => c.name === tour);
  const payee = await api.post('payees', { name: trip });
  const goal = { kind: 'spend', amount: 10000, deadline: day(-12).slice(0, 7), expenses: [] };
  await api.post('planning/goals', { ...goal, name: trip, accounts: [{ accountId: pot.id }], funds: [] });
  await api.post('planning/goals', { ...goal, name: tour, accounts: [], funds: [{ categoryId: category.id }] });
  await api.post('transactions', { accountId: pot.id, payeeId: payee.id, amount: 1000, date: day(0) });
  await api.post('transactions', { accountId: pot.id, payeeId: payee.id, amount: 9000, date: day(-6, 5) });
  await api.post('transactions', { accountId: api.checking.id, payeeId: payee.id, categoryId: category.id, amount: -10000, date: day(-6, 5) });
  const goals = (await api.get('planning/goals')).goals as { name: string; saved: number; spent: number; done: boolean }[];
  expect(goals.find((g) => g.name === trip)).toMatchObject({ saved: 1000, done: false });
  expect(goals.find((g) => g.name === tour)).toMatchObject({ saved: 0, spent: 0, done: false });
  await page.goto('/plan?tab=goals');
  const card = page.getByRole('list', { name: 'Goals' }).getByRole('listitem').filter({ hasText: trip }).first();
  await expect(card.getByText('₹1,000 of ₹10,000')).toBeVisible();
  // The account list still has both deposits.
  expect((await api.get('accounts')).find((a: { id: string }) => a.id === pot.id).balance).toBe(10000);
});
