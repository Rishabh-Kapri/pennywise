import { expect, test, type Page } from '@playwright/test';
import { day, demo } from './support';

test.use({ viewport: { width: 1440, height: 1000 } });

type Api = Awaited<ReturnType<typeof demo>>;

const today = day(0, new Date().getDate());
const read = async (api: Api, id: string) => (await api.get(`transactions/normalized?id=${id}`)).data?.[0];
const tick = (page: Page, id: string) => page.getByTestId(`transaction-${id}`).getByRole('checkbox');

/** A new account with a payment for each amount. */
async function wallet(api: Api, amounts: number[]) {
  const stamp = String(Date.now()).slice(-7);
  const account = await api.post('accounts', { name: `Wallet ${stamp}`, type: 'checking' });
  const ids: string[] = [];
  for (const amount of amounts) {
    const payee = await api.post('payees', { name: `Shop ${stamp} ${-amount}` });
    const [created] = await api.post('transactions', { accountId: account.id, payeeId: payee.id, amount, date: today });
    ids.push(created.id);
  }
  return { account, ids };
}

/** Clicks Delete, runs `behind` while the confirmation is open, accepts it, and returns the server's answer. */
async function deleteSelected(page: Page, behind: () => Promise<unknown> = async () => {}) {
  const dialog = page.waitForEvent('dialog');
  const response = page.waitForResponse((r) => r.url().endsWith('/transactions/bulk-delete'));
  const click = page
    .getByRole('toolbar', { name: 'Selected transactions' })
    .getByRole('button', { name: 'Delete' })
    .click();
  const confirmation = await dialog;
  await behind();
  await confirmation.accept();
  await click;
  return response;
}

test('bulk delete refuses a batch when a selected payment changed', async ({ page }, info) => {
  const api = await demo(page);
  const { account, ids } = await wallet(api, [-100, -250]);
  const [changed, untouched] = ids;
  await page.goto(`/accounts?account=${account.id}`);
  for (const id of ids) await tick(page, id).check();
  await page.screenshot({ path: info.outputPath('1-selected.png') });

  const refused = await deleteSelected(page, async () => {
    await api.patch(`transactions/${changed}`, { ...(await read(api, changed)), amount: -9000 });
  });
  console.log('POST bulk-delete', refused.request().postData(), refused.status(), await refused.text());
  const after = [await read(api, changed), await read(api, untouched)];
  console.log('After', after.map((txn) => txn?.amount ?? 'deleted'));
  await page.waitForTimeout(700); // the toast slides in
  await page.screenshot({ path: info.outputPath('2-confirmed.png') });
  expect(refused.status()).toBe(412);
  expect((await refused.json()).code).toBe('TRANSACTION_VERSION_CONFLICT');
  expect(after.map((txn) => txn?.amount)).toEqual([-9000, -250]);

  // The new amount is on screen, and only a fresh tick can delete it.
  await expect(page.getByText('Nothing was deleted', { exact: false }).first()).toBeVisible();
  await expect(page.getByTestId(`transaction-${changed}`)).toContainText('9,000');
  // The account in the sidebar has the new total too: 9,000 + 250.
  await expect(page.getByRole('button').filter({ hasText: account.name })).toContainText('9,250');
  await expect(tick(page, changed)).not.toBeChecked();
  await expect(tick(page, untouched)).toBeChecked();
  await tick(page, changed).check();
  expect(await (await deleteSelected(page)).json()).toEqual({ deleted: 2 });
  await expect(page.getByTestId(`transaction-${changed}`)).toHaveCount(0);
});

test('a list reload does not refresh the version of a ticked payment', async ({ page }) => {
  const api = await demo(page);
  const { account, ids } = await wallet(api, [-100, -5]);
  await page.goto(`/accounts?account=${account.id}`);
  await tick(page, ids[0]).check();
  await api.patch(`transactions/${ids[0]}`, { ...(await read(api, ids[0])), amount: -9000 });
  // Deleting another payment from its panel reloads the list.
  await page.getByTestId(`transaction-${ids[1]}`).getByText('₹5', { exact: false }).first().click();
  await page.locator('button:text-is("Delete"):not([role="toolbar"] button)').click();
  await expect(page.getByTestId(`transaction-${ids[0]}`)).toContainText('9,000');
  const answer = await deleteSelected(page);
  console.log('POST bulk-delete after a reload', answer.request().postData(), answer.status(), await answer.text());
  expect(answer.status()).toBe(412);
  expect((await read(api, ids[0])).amount).toBe(-9000);
});

test('bulk delete removes both ticked legs of a transfer once', async ({ page }) => {
  const api = await demo(page);
  const { account, ids } = await wallet(api, [-79]);
  const target = (await api.get('accounts')).find((a: { id: string }) => a.id === api.checking.id);
  const [created] = await api.post('transactions', {
    accountId: account.id, payeeId: target.transferPayeeId, amount: -161, date: today,
  });
  const leg = await read(api, created.id);
  const other = await read(api, leg.transferTransactionId);
  await page.goto('/transactions');
  await tick(page, leg.id).check();
  await tick(page, other.id).check();

  const answer = await deleteSelected(page);
  console.log('POST bulk-delete', answer.request().postData(), answer.status(), await answer.text());
  expect(answer.status()).toBe(200);
  expect(await read(api, leg.id)).toBeFalsy();
  expect(await read(api, other.id)).toBeFalsy();
  expect((await read(api, ids[0])).amount).toBe(-79);
});
