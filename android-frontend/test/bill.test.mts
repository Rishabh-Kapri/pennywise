import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { finish, test } from './harness.mts';
import { billForm, billSplit, billText, finishBill, settled, type Bill } from '../src/features/transactions/bill.ts';

const bill = (change: Partial<Bill> = {}): Bill => ({
  id: 'b', status: 'waiting', accountId: 'hdfc', mimeType: 'image/jpeg', createdAt: '', problem: "The date couldn't be read.",
  draft: { shop: 'Mart', date: '', amount: 100, categoryId: 'food', parts: [{ categoryId: 'food', amount: 60 }, { categoryId: 'home', amount: 40 }] },
  ...change,
});
const payment = { id: 't', payee: 'Mart', date: '2026-12-01', amount: 1950, hasDocuments: true };

await test('each state says what happened', async () => {
  assert.deepEqual(billText(bill()), { title: 'Mart, ₹100', detail: "The date couldn't be read." });
  assert.equal(billText(bill({ draft: undefined })).title, 'A bill');
  assert.equal(billText(bill({ status: 'added', transaction: payment })).title, 'Added Mart, ₹1,950');
  assert.equal(billText(bill({ status: 'matched', transaction: payment })).title, 'Attached to Mart, ₹1,950');
});

await test('a waiting bill keeps its split until the amount changes', async () => {
  const waiting = bill();
  const form = { ...billForm(waiting), date: '2026-12-01' };
  assert.equal(finishBill(waiting, billForm(waiting)), 'Choose the date you paid.');
  assert.deepEqual(finishBill(waiting, form), { accountId: 'hdfc', payeeName: 'Mart', date: '2026-12-01', amount: 100, categoryId: null });
  const changed = { ...form, amount: '90' };
  assert.equal(billSplit(waiting, changed), null);
  assert.equal(finishBill(waiting, changed), 'Choose a category.');
  assert.equal(typeof finishBill(waiting, { ...changed, categoryId: 'home' }), 'object');
});

await test('the list is reloaded once a bill has been read', async () => {
  const reading = bill({ status: 'reading' });
  assert.equal(settled([reading], [reading]), false);
  assert.equal(settled([reading], [bill({ status: 'added' })]), true);
  assert.equal(settled([], [bill({ status: 'added' })]), false);
});

await test('the web and Android apps carry the same rules', async () => {
  const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8');
  assert.equal(
    read('../src/features/transactions/bill.ts'),
    read('../../react-frontend/src/features/transactions/bill.ts'),
  );
});

finish();
