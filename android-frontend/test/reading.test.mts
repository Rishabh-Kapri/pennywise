import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { finish, test } from './harness.mts';
import { rupees } from '../src/features/transactions/split.ts';
import { callFacts, callPlace, callProblem, extraNote, itemNote, pendingPayments, readingText, runNote, unreadText, withPaymentReading, withReadings, type DocumentReading, type ReadingCall } from '../src/features/documents/reading.ts';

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

await test('says which model ran and what it took', async () => {
  const call: ReadingCall = {
    purpose: 'receipt_read', provider: 'ollama', model: 'gemma', cloud: false, status: 'ok', latencyMs: 27456,
    inputTokens: 1764, outputTokens: 57, costMicros: 0, startedAt: ''
  };
  assert.equal(callPlace(call), 'your server');
  assert.equal(callFacts(call), '27.5 s · 1,764 tokens in, 57 out');
  const cloud = { ...call, cloud: true, provider: 'openrouter', costMicros: 4200, latencyMs: 75_000 };
  assert.equal(callPlace(cloud), 'openrouter, cloud');
  assert.equal(callFacts(cloud), '1 min 15 s · 1,764 tokens in, 57 out · $0.0042');
  assert.match(callFacts({ ...cloud, costMicros: undefined, stopReason: 'max_tokens' }), /cost not reported · cut off at its token limit$/);
  assert.equal(callProblem(call), '');
  assert.equal(callProblem({ ...call, status: 'error', error: 'out of memory' }), 'Failed: out of memory');
  assert.equal(callProblem({ ...call, status: 'error' }), 'Failed');
  assert.equal(runNote({ requestedAt: '', attempts: 1, calls: [] }), '');
});

await test('the web app has the same file', async () => {
  const read = (app: string) => readFileSync(new URL(`../../${app}/src/features/documents/reading.ts`, import.meta.url), 'utf8');
  assert.equal(read('android-frontend'), read('react-frontend'));
});

finish();
