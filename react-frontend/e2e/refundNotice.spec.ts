import { expect, test } from '@playwright/test';
import { day, demo } from './support';

// The demo stack reads no email, so the shop's message is a stand-in. The
// payments and the rest of the page are the real API's.
test('a refund a shop announced is expected for the payment the user picks', async ({ page }) => {
  const api = await demo(page);
  const name = `Railbook ${Date.now()}`;
  const payee = await api.post('payees', { name });
  const buy = async (date: string, amount: number) => {
    const saved = await api.post('transactions', { accountId: api.checking.id, payeeId: payee.id, date, amount, note: '' });
    return { id: saved.id ?? saved[0].id, date, amount, payee: name, account: api.checking.name };
  };
  const purchases = [await buy(day(1, 3), -1900), await buy(day(1, 2), -2000)];
  const notice = { party: name, receivedOn: day(1, 9), purchases, amount: 1840.5 };
  let waiting: object[] = [
    { ...notice, id: 'first', reference: '4400112233', dueDate: day(1, 16) },
    { ...notice, id: 'second', amount: 250, purchases: [] },
  ];
  const sent: unknown[] = [];
  await page.route('**/api/expected-payments/notices**', (route) => {
    const request = route.request();
    const id = request.url().split('/notices/')[1];
    if (request.method() !== 'GET') {
      sent.push([request.method(), id, request.postDataJSON()]);
      waiting = waiting.filter((n) => (n as { id: string }).id !== id);
    }
    return route.fulfill({ json: request.method() === 'GET' ? waiting : { id } });
  });

  await page.goto('/settings?section=owed');
  const first = page.getByRole('region', { name: `${name} says ₹1,841 is coming back` });
  await expect(first.getByText(/Ref 4400112233/)).toBeVisible();
  await expect(first.getByRole('button', { name: 'Expect it' })).toBeDisabled();
  await first.getByLabel(/₹2,000/).check();
  await page.screenshot({ path: 'test-results/refund-notice.png', fullPage: true });
  await first.getByRole('button', { name: 'Expect it' }).click();
  await expect(first).toBeHidden();

  const second = page.getByRole('region', { name: `${name} says ₹250` });
  await expect(second.getByText(/No payment to/)).toBeVisible();
  await expect(second.getByRole('button', { name: 'Expect it' })).toBeEnabled();
  await second.getByRole('button', { name: 'Dismiss' }).click();
  await expect(second).toBeHidden();
  expect(sent).toEqual([
    ['POST', 'first', { transactionId: purchases[1].id }],
    ['DELETE', 'second', null],
  ]);
});
