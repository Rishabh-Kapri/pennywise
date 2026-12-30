import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { finish, test } from './harness.mts';
import { rupees } from '../src/features/transactions/split.ts';
import { extraNote, itemNote, pendingPayments, readingText, unreadText, withPaymentReading, withReadings, type DocumentReading } from '../src/features/documents/reading.ts';

const doc = (id: string, transactionId: string, status?: DocumentReading['status']) => ({
  id,
  transactionId,
  reading: status ? { status } : undefined
});

await test('pages of one receipt are followed and updated together', async () => {
  const docs = [doc('a', '1', 'queued'), doc('b', '1', 'reading'), doc('c', '2', 'ready'), doc('d', '3')];
  assert.deepEqual(pendingPayments(docs), ['1']);
  const fresh = withReadings(docs, [doc('a', '1', 'ready'), doc('b', '1', 'ready')]);
  assert.deepEqual(fresh.map((d) => d.reading?.status), ['ready', 'ready', 'ready', undefined]);
  const again = withPaymentReading(docs, '3', { status: 'queued' });
  assert.equal(again[3].reading, undefined, "a file that can't be read stays so");
  assert.equal(withPaymentReading(docs, '2', { status: 'queued' })[2].reading?.status, 'queued');
});

await test('says how far a reading got', async () => {
  assert.equal(readingText({ status: 'ready', items: [{ name: 'MILK', amount: 1 }] }), '1 item');
  assert.equal(readingText({ status: 'failed', error: 'No model.' }), 'No model.');
  assert.equal(itemNote({ name: 'AMUL', what: 'milk', category: 'Groceries', amount: 1 }), 'milk · Groceries');
  assert.equal(itemNote({ name: 'AMUL', amount: 1 }), '');
  assert.equal(extraNote({ name: 'Discount', amount: -40.5, included: true }), 'already in the prices');
  assert.equal(extraNote({ name: 'Delivery', amount: 40 }), '');
  assert.equal(rupees(-6024.25), '-₹6,024.25');
  assert.equal(unreadText(1), "1 payment has a receipt that hasn't been read.");
  assert.equal(unreadText(15), "15 payments have receipts that haven't been read.");
});

await test('the web app has the same file', async () => {
  const read = (app: string) => readFileSync(new URL(`../../${app}/src/features/documents/reading.ts`, import.meta.url), 'utf8');
  assert.equal(read('android-frontend'), read('react-frontend'));
});

finish();
