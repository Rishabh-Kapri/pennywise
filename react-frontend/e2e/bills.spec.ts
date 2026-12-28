import { expect, test } from '@playwright/test';
import { demo } from './support';

// The day here, as the app counts it. In UTC it's still yesterday after midnight in India.
const daysAhead = (n: number) => new Date(Date.now() + n * 86400000).toLocaleDateString('en-CA');

test('a tracked payment waits for the bank entry and is counted once', async ({ page }) => {
  const api = await demo(page);
  // Letters only: bills with alike names and close dates count as one.
  const word = () => Array.from({ length: 10 }, () => String.fromCharCode(97 + Math.floor(Math.random() * 26))).join('');
  const name = word();
  const plumber = word();
  const payee = await api.post('payees', { name });
  await page.goto('/settings?section=recurring');
  await page.getByRole('button', { name: 'New', exact: true }).click();
  await expect(page.getByText('Wait for the payment')).toBeVisible();
  await page.screenshot({ path: 'test-results/recurring-form.png', fullPage: true });
  const rule = await api.post('recurring-transactions', {
    name, accountId: api.checking.id, payeeId: payee.id, amount: -1200, note: '', frequency: 'MONTHLY', intervalCount: 1,
    nextDate: daysAhead(4), mode: 'track', autopay: true, subscription: false,
  });
  expect(rule.mode).toBe('track');
  await page.goto('/settings?section=bills');
  const card = page.getByRole('region', { name: `${name} bill` }).first();
  await expect(card.getByText('Taken automatically in 4 days')).toBeVisible();
  await expect(card.getByText(/waiting for the bill/)).toBeVisible();
  await page.screenshot({ path: 'test-results/bills.png', fullPage: true });

  const balance = async () => (await api.get('accounts')).find((a: { id: string }) => a.id === api.checking.id).balance;
  const before = await balance();
  await api.post('transactions', { accountId: api.checking.id, payeeId: payee.id, date: daysAhead(0), amount: -1260, note: '' });
  expect(await balance()).toBeCloseTo(before - 1260);
  const mine = (await api.get('bills')).filter((b: { party: string }) => b.party === name);
  expect(mine[0]).toMatchObject({ status: 'paid', payment: { amount: -1260 } });
  await page.reload();
  await page.getByRole('button', { name: /settled/ }).click();
  await expect(page.getByRole('region', { name: `${name} bill` }).getByText(/^Paid /)).toBeVisible();

  await page.getByRole('button', { name: 'Add a bill' }).click();
  const form = page.getByRole('region', { name: 'Add a bill' });
  await form.getByLabel('Who to pay').fill(plumber);
  await form.getByLabel('Amount ₹').fill('800');
  await form.getByLabel('Due').fill(daysAhead(-1));
  await form.getByRole('button', { name: 'Save' }).click();
  const manual = page.getByRole('region', { name: `${plumber} bill` });
  await expect(manual.getByText('Payment not seen yet')).toBeVisible();
  await manual.getByRole('button', { name: 'Mark paid' }).click();
  await expect(manual.getByText('Marked paid')).toBeVisible();
});

// The demo stack reads no email, so the bill and its message are stand-ins.
test('a bill that could not be read shows its email, to fill it in from', async ({ page }) => {
  await demo(page);
  const bill = { id: 'b1', party: 'Skynet', dueDate: '', amount: 0, estimated: false, autopay: false, status: 'upcoming', fromMessage: true,
    problem: "Couldn't read the amount and the due date. Fill it in from the bill." };
  let saved: unknown;
  const power = { ...bill, id: 'b2', party: 'Citypower', dueDate: daysAhead(5), amount: 900, problem: '', files: [{ id: 'f1', fileName: 'power.pdf' }] };
  let opened = false;
  let openedSaved = false;
  await page.route(/\/api\/bills(\/b[12].*)?$/, async (route) => {
    const request = route.request();
    if (request.method() === 'PUT') {
      saved = request.postDataJSON();
      return route.fulfill({ json: { id: 'b1' } });
    }
    if (request.url().endsWith('/files/0')) {
      opened = true;
      return route.fulfill({ contentType: 'application/pdf', body: '%PDF-1.4' });
    }
    if (request.url().endsWith('/message')) {
      return route.fulfill({ json: { sender: 'Skynet <bills@skynet.example>', subject: 'Your broadband bill is ready', receivedAt: '2026-12-20T06:00:00Z',
        text: 'Hello,\nYour bill for December is ready.\nAmount payable: Rs 1,178.82\nPay by 5 Jan 2027', files: ['dec-bill.pdf'] } });
    }
    if (request.url().endsWith('/files/f1')) {
      openedSaved = true;
      return route.fulfill({ contentType: 'application/pdf', body: '%PDF-1.4' });
    }
    return route.fulfill({ json: [bill, power] });
  });
  await page.goto('/settings?section=bills');
  const read = page.getByRole('region', { name: 'Citypower bill' });
  const popup2 = page.waitForEvent('popup');
  await read.getByRole('button', { name: 'Open the bill' }).click();
  await (await popup2).close();
  expect(openedSaved).toBe(true);
  const card = page.getByRole('region', { name: 'Skynet bill needs you' });
  await expect(card.getByText('Your broadband bill is ready')).toBeVisible();
  await expect(card.getByRole('group', { name: 'Message' })).toContainText('Amount payable: Rs 1,178.82');
  await page.screenshot({ path: 'test-results/bill-message.png' });
  const popup = page.waitForEvent('popup');
  await card.getByRole('button', { name: 'Open the bill' }).click();
  await (await popup).close();
  expect(opened).toBe(true);
  await card.getByLabel('Amount ₹').fill('1178.82');
  await card.getByLabel('Due').fill('2027-01-05');
  await card.getByRole('button', { name: 'Save' }).click();
  await expect.poll(() => saved).toEqual({ party: 'Skynet', amount: 1178.82, dueDate: '2027-01-05' });
});
