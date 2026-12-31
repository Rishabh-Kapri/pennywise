import assert from 'node:assert';
import { readFileSync } from 'node:fs';
import { finish, test } from './harness.mts';
import { markText, messageFields, reachedBy, readFrom } from '../src/features/jobs/messageRead.ts';
import { answeredText, expectedText, expectedTitle, inPlace, lateText } from '../src/features/owed/owedText.ts';
import type { ExpectedPayment } from '../src/features/owed/useExpectedPayments.ts';

const entities = { account: 'XX4523', merchant: 'CORNER BISTRO', amount: 842, date: '2026-12-23T00:00:00Z' };
const marks = (text: string, more = {}) => markText(text, { entities: { ...entities, ...more } }).filter((p) => p.from).map((p) => p.text);

await test('marks each detail where the message says it, once', async () => {
  const text = 'INR 842.00 was debited from account ending 4523 to CORNER BISTRO on 23-12-26. Bal INR 842.00';
  assert.deepEqual(marks(text), ['INR 842.00', '4523', 'CORNER BISTRO', '23-12-26']);
  assert.equal(markText(text, { entities }).map((p) => p.text).join(''), text);
});

await test('knows how banks write amounts and dates, and leaves other numbers alone', async () => {
  assert.deepEqual(marks('Rs.1,24,842 on 23 Dec 2026', { amount: 124842 }), ['Rs.1,24,842', '23 Dec 2026']);
  assert.deepEqual(marks('Paid Rs 842.5', { amount: 842.5 }), ['Rs 842.5']);
  assert.deepEqual(marks('Ref 9842001 and 1842 and 842.75', {}), []);
  assert.deepEqual(marks('for 842 only', {}), ['842']);
  assert.deepEqual(marks('Card XX4523 used on Dec 23, 2026', { account: 'HDFC (4523)' }), ['XX4523', 'Dec 23, 2026']);
});

await test('reads each step from its own job', async () => {
  const verdict = { messageType: 'transaction', isTransaction: true, type: 'debit' };
  const checked = readFrom({ type: 'message.received', payload: { sender: 'x' }, result: { output: verdict } });
  assert.deepEqual(messageFields(checked).slice(0, 2).map((f) => f.value), ['Payment', undefined]);
  const created = readFrom({ type: 'transaction.create', payload: { verdict, entities, prediction: { payeeName: 'Corner Bistro', categoryName: 'Dining Out', source: 'memory' } } });
  const category = messageFields(created).find((f) => f.label === 'Category');
  assert.equal(category?.value, 'Dining Out');
  assert.ok(reachedBy('message.lookup', category!.from) && !reachedBy('message.verify', category!.from));
  const refund = readFrom({ type: 'message.extract', payload: { verdict: { messageType: 'refund', isTransaction: false } }, result: { output: { party: 'Railbook', amount: 1840.5, reference: '44' } } });
  assert.deepEqual(messageFields(refund).map((f) => f.value), ['Refund on its way', '₹1,840.50', 'Railbook', undefined, '44']);
});

const owed: ExpectedPayment = { id: 'e', kind: 'refund', party: 'Northwind', amount: 500, received: 0, status: 'waiting', matches: [] };

await test('says where expected money stands', async () => {
  assert.equal(expectedTitle(owed), 'Refund from Northwind is on its way');
  assert.equal(expectedTitle({ ...owed, follow: { state: 'found', text: '' } }), 'Refund from Northwind may be here');
  assert.equal(expectedText({ ...owed, follow: { state: 'watching', text: 'Checking.' } }), '₹500 to come. Checking.');
  assert.equal(expectedText({ ...owed, status: 'received', received: 500 }), '₹500 came back.');
  assert.equal(lateText({ ...owed, status: 'overdue', dueDate: '2026-12-20' }, '2026-12-21'), '1 day late');
  assert.equal(lateText({ ...owed, dueDate: '2026-12-20' }, '2026-12-19'), '');
});

await test('says what an answer did', async () => {
  const credit = { id: 'c', date: '2026-12-22', payee: '', account: '', amount: 500 };
  const done = { ...owed, status: 'received' as const, received: 500 };
  assert.deepEqual(answeredText(done, { credit, matched: true, into: 'Shopping' }), { title: 'Refund from Northwind received', text: '₹500 went back into Shopping.' });
  assert.equal(answeredText(owed, { credit, matched: false }).title, 'Still waiting on Northwind');
});

await test('an answered row keeps its place', async () => {
  const [a, b, c] = ['a', 'b', 'c'].map((id) => ({ ...owed, id }));
  const places = new Map<string, number>();
  const asking = { ...c, suggestion: { id: 't', date: '', payee: '', account: '', amount: 1 } };
  const ids = (rows: ExpectedPayment[]) => inPlace(places, rows).map((e) => e.id).join('');
  assert.equal(ids([a, b, asking]), 'cab');
  assert.equal(ids([a, b, { ...c, status: 'received' }]), 'cab');
  assert.equal(ids([{ ...owed, id: 'd' }, b, a]), 'abd');
});

await test('both apps share the files', async () => {
  const read = (app: string, file: string) => readFileSync(new URL(`../../${app}/src/${file}`, import.meta.url), 'utf8');
  for (const file of ['features/jobs/messageRead.ts', 'features/owed/owedText.ts', 'utils/day.ts']) {
    assert.equal(read('android-frontend', file), read('react-frontend', file), file);
  }
});

finish();
