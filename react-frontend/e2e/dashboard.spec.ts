import { expect, test } from '@playwright/test';
import { day, demo } from './support';

test('Home and Budget count carried money before warning about overspending', async ({ page }) => {
  const api = await demo(page);
  const month = day(0).slice(0, 7);
  const previous = day(1).slice(0, 7);
  const name = `Market ${Date.now()}`;
  const food = (await api.get('category-groups')).find((g: { name: string }) => g.name === 'Food');
  const category = await api.post('categories', { name, categoryGroupId: food.id });
  const payee = await api.post('payees', { name });
  const assign = (month: string, rupees: number) =>
    api.post('categories/move', { from: null, to: category.id, month, amountMinor: rupees * 100 });
  const spend = (rupees: number) =>
    api.post('transactions', {
      accountId: api.checking.id,
      categoryId: category.id,
      date: day(0),
      payeeId: payee.id,
      amount: -rupees,
    });
  await assign(previous, 900);
  await assign(month, 100);
  await spend(500);
  await page.reload();

  const spending = page.getByRole('region', { name: 'Spending by group' });
  await spending.getByRole('button', { name: /Food/ }).click();
  const row = spending.getByRole('link', { name: new RegExp(name) });
  await expect(row.getByText('₹500', { exact: true })).toHaveCount(2);
  await expect(row.getByRole('meter')).toHaveAttribute('aria-valuenow', '50');
  const request = page.waitForRequest((r) => {
    const url = new URL(r.url());
    return (
      url.pathname.endsWith('/transactions/normalized') &&
      url.searchParams.get('categoryId[]') === category.id &&
      url.searchParams.get('startDate') === day(0) &&
      url.searchParams.get('endDate') === day(-1, 0)
    );
  });
  await row.click();
  await request;
  await expect(page.getByRole('button', { name: `Remove category filter ${name}` })).toBeVisible();
  await page.goto('/budget');
  await page.getByRole('row').filter({ hasText: name }).getByText(name, { exact: true }).click();
  const details = page.getByRole('complementary', { name: `${name} details` });
  await expect(details.getByText('On track')).toBeVisible();
  await expect(details.getByText('₹500 spent of ₹1,000')).toBeVisible();
  await expect(details.getByText('₹900', { exact: true })).toBeVisible();
  await spend(525);
  await page.goto('/dashboard');
  await spending.getByRole('button', { name: /Food/ }).click();
  await expect(row.getByText('₹1,025', { exact: true })).toBeVisible();
  await expect(row.getByText('-₹25', { exact: true })).toBeVisible();
  const budget = page.getByRole('region', { name: 'Budget', exact: true });
  const showAll = budget.getByRole('button', { name: 'Show all' });
  if (await showAll.isVisible()) await showAll.click();
  await budget.getByRole('link', { name: new RegExp(name) }).click();
  await expect(details.getByText('Overspent', { exact: true })).toBeVisible();
  await expect(details.getByRole('button', { name: /Cover overspending · assign ₹25/ })).toBeVisible();
});

test('Home changes the transaction window with the month and opens the matching report', async ({ page }) => {
  await demo(page);
  await page.getByRole('heading', { name: 'Cash flow' }).waitFor();
  const trend = page.getByRole('group', { name: '6-month trend' });
  await expect(trend.locator('svg.recharts-surface')).toBeVisible();
  const previous = day(1).slice(0, 7);
  const loaded = page.waitForResponse((r) => {
    const url = new URL(r.url());
    return (
      url.pathname.endsWith('/transactions/normalized') &&
      url.searchParams.get('startDate') === day(1) &&
      url.searchParams.get('endDate') === day(0, 0)
    );
  });
  await page.getByRole('button', { name: 'Previous month' }).click();
  const latest = (await (await loaded).json()).data[0];
  const transactions = page.getByRole('region', { name: 'Latest transactions' });
  await expect(transactions.getByRole('link').nth(1)).toHaveAttribute('href', `/transactions/${latest.id}`);
  await expect(trend.locator('svg.recharts-surface')).toBeVisible();
  await page.getByRole('button', { name: 'View report' }).click();
  const [year, month] = previous.split('-');
  for (const label of ['Start month', 'End month']) {
    await expect(page.getByLabel(label, { exact: true })).toHaveValue(String(Number(month)));
    await expect(page.getByLabel(`${label} year`)).toHaveValue(year);
  }
});

test('Home separates transfers and opening balances from income and spending', async ({ page }) => {
  const api = await demo(page);
  const cash = page.getByRole('region', { name: 'Cash flow' });
  const values = cash.getByRole('definition');
  await expect(values).toHaveCount(3);
  const [income, spending, change] = await values.allTextContents();
  const amount = (text: string) => Number(text.replace(/[₹,]/g, ''));
  const breakdown = cash.getByRole('button', { name: 'How net cash flow is calculated' });
  const investments = page.getByText('Saved and invested', { exact: true }).locator('..').locator('strong');
  await breakdown.click();
  const saved = amount(await investments.innerText());
  await breakdown.click();
  const id = Date.now();
  await api.post('accounts', {
    name: `Deposit ${id}`,
    type: 'checking',
    budgetStartDate: day(0),
    budgetOpeningBalance: 5000,
  });
  const fund = await api.post('accounts', { name: `Fund ${id}`, type: 'asset', balance: 0 });
  const payeeId = (await api.get('accounts')).find((a: { id: string }) => a.id === fund.id).transferPayeeId;
  const categoryId = (await api.get('categories')).find((c: { name: string }) => c.name === 'Groceries').id;
  await api.post('transactions', { date: day(0), accountId: api.checking.id, payeeId, categoryId, amount: -1200 });
  await page.reload();
  await expect(values.nth(2)).not.toHaveText(change);
  await expect(values.nth(0)).toHaveText(income);
  await expect(values.nth(1)).toHaveText(spending);
  expect(amount(await values.nth(2).innerText())).toBeCloseTo(amount(change) - 1200, 2);
  await breakdown.click();
  expect(amount(await investments.innerText())).toBeCloseTo(saved - 1200, 2);
});

test('a full refund in another month keeps both months in the spending breakdown', async ({ page }) => {
  const api = await demo(page);
  const name = `Refund ${Date.now()}`;
  const food = (await api.get('category-groups')).find((g: { name: string }) => g.name === 'Food');
  const category = await api.post('categories', { name, categoryGroupId: food.id });
  const payee = await api.post('payees', { name });
  const payment = { accountId: api.checking.id, categoryId: category.id, payeeId: payee.id };
  await api.post('transactions', { ...payment, date: day(1), amount: -550 });
  await api.post('transactions', { ...payment, date: day(0), amount: 550 });
  await page.reload();

  const spending = page.getByRole('region', { name: 'Spending by group' });
  const row = spending.getByRole('link', { name: new RegExp(name) });
  await spending.getByRole('button', { name: /Food/ }).click();
  await expect(row.getByText('-₹550', { exact: true })).toBeVisible();
  await expect(row.getByRole('meter')).toHaveCount(0);
  await page.getByRole('button', { name: 'Previous month' }).click();
  await spending.getByRole('button', { name: /Food/ }).click();
  await expect(row.getByText('₹550', { exact: true })).toBeVisible();
});

test('Home supports keyboard drill-down and restores focus on return', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: 'reduce' });
  const api = await demo(page);
  // The demo budget has no groceries in the first days of a month.
  const categoryId = (await api.get('categories')).find((c: { name: string }) => c.name === 'Groceries').id;
  const payee = await api.post('payees', { name: `Grocer ${Date.now()}` });
  await api.post('transactions', { accountId: api.checking.id, categoryId, payeeId: payee.id, date: day(0), amount: -100 });
  await page.reload();
  const spending = page.getByRole('region', { name: 'Spending by group' });
  const food = spending.getByRole('button', { name: /Food/ });
  await food.press('Enter');
  const back = spending.getByRole('button', { name: 'All groups' });
  await expect(back).toBeFocused();
  await expect(spending.getByRole('link', { name: /Groceries/ })).toBeVisible();
  await back.press('Enter');
  await expect(food).toBeFocused();
});
