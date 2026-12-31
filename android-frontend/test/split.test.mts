import { refundRoom } from '../src/features/owed/useExpectedPayments.ts';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { finish, test } from './harness.mts';
import {
  categoryLabel,
  describeParts,
  isSplit,
  mainCategory,
  refundInto,
  removePart,
  setPartAmount,
  shareIn,
  signedParts,
  splitProblem,
  startSplit,
  unassigned,
} from '../src/features/transactions/split.ts';

const amounts = (parts: { amount: number }[]) => parts.map((p) => p.amount);
const named = (...values: number[]) => values.map((amount, i) => ({ categoryId: 'abc'[i], amount }));

await test('typing one amount gives the rest to the other row', async () => {
  const start = startSplit(-6000, 'tools');
  assert.deepEqual(start, [
    { categoryId: 'tools', amount: 6000 },
    { categoryId: '', amount: 0 },
  ]);
  assert.deepEqual(amounts(setPartAmount(-6000, start, 0, 4200)), [4200, 1800]);
  assert.deepEqual(amounts(setPartAmount(-6000, start, 1, 1800)), [4200, 1800]);
});

await test('a third row takes from the one before it and leaves the first alone', async () => {
  assert.deepEqual(amounts(setPartAmount(6000, named(4200, 1800, 0), 2, 800)), [4200, 1000, 800]);
  assert.deepEqual(amounts(setPartAmount(6000, named(4200, 1000, 800), 0, 4000)), [4000, 1000, 1000]);
});

await test('amounts add up to the paisa', async () => {
  const parts = setPartAmount(100.1, startSplit(100.1, 'a'), 0, 33.37);
  assert.deepEqual(amounts(parts), [33.37, 66.73]);
  assert.equal(unassigned(100.1, parts), 0);
  assert.equal(unassigned(0.3, named(0.1, 0.2)), 0);
});

await test('removing a row hands its amount on, and one row left is no split', async () => {
  assert.deepEqual(amounts(removePart(6000, named(4200, 1000, 800), 1)), [4200, 1800]);
  const one = removePart(6000, named(4200, 1800), 0);
  assert.deepEqual(one, [{ categoryId: 'b', amount: 6000 }]);
  assert.equal(isSplit(one), false);
});

await test('says what stops a split from being saved', async () => {
  assert.equal(splitProblem(-6000, null), null);
  assert.equal(splitProblem(-6000, []), null);
  assert.equal(splitProblem(-6000, named(4200, 1800)), null);
  assert.equal(splitProblem(-6200.5, named(4200, 1800)), '₹200.50 still needs a category');
  assert.equal(splitProblem(-5800, named(4200, 1800)), 'The parts come to ₹200 more than the payment');
  assert.equal(splitProblem(-6000, named(6000, 0)), 'Give each part an amount');
  assert.equal(splitProblem(-6000, startSplit(-6000, 'a')), 'Choose a category for each part');
  assert.equal(
    splitProblem(-2, [
      { categoryId: 'a', amount: 1 },
      { categoryId: 'a', amount: 1 },
    ]),
    'Use each category only once',
  );
  // more than the payment in the first row: the second can't go below nothing
  assert.deepEqual(amounts(setPartAmount(6000, named(4200, 1800), 0, 7000)), [7000, 0]);
});

await test('parts are sent in the payment’s direction, whichever way they came', async () => {
  assert.deepEqual(amounts(signedParts(-6000, named(4200, 1800))), [-4200, -1800]);
  assert.deepEqual(amounts(signedParts(6000, named(-4200, -1800))), [4200, 1800]);
});

await test('labels, shares and the main category', async () => {
  const parts = named(-1800, -4200);
  assert.equal(mainCategory(parts), 'b');
  assert.equal(categoryLabel('Tools', parts), 'Tools + 1 more');
  assert.equal(categoryLabel('Tools', null), 'Tools');
  assert.equal(categoryLabel(null, null), '');
  assert.equal(shareIn(parts, ['a']), 1800);
  assert.equal(shareIn(parts, ['a', 'b']), null);
  assert.equal(shareIn(parts, []), null);
  assert.equal(shareIn(null, ['a']), null);
  assert.equal(describeParts(parts, (id) => (id === 'a' ? 'Groceries' : undefined)), 'Groceries ₹1,800, Category ₹4,200');
});

await test('money back goes where the purchase was, and asks only when it has to', async () => {
  const purchase = { amount: -6000, categoryId: 'a', categoryParts: named(-4200, -1800) };
  assert.equal(refundInto(purchase, { amount: 6000 }), 'split');
  assert.equal(refundInto(purchase, { amount: 5999.6 }), 'split');
  assert.deepEqual(refundInto(purchase, { amount: 1800 }), { categoryId: 'b' });
  assert.equal(refundInto(purchase, { amount: 1800, categoryId: 'b' }), null);
  assert.equal(refundInto(purchase, { amount: 500 }), 'ask');
  assert.equal(refundInto({ ...purchase, categoryParts: named(-3000, -3000) }, { amount: 3000 }), 'ask');
  assert.deepEqual(refundInto({ amount: -900, categoryId: 'a' }, { amount: 100 }), { categoryId: 'a' });
  assert.equal(refundInto({ amount: -900 }, { amount: 900 }), null);
});

await test('the web carries the same file', async () => {
  const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8');
  assert.equal(
    read('../../react-frontend/src/features/transactions/split.ts'),
    read('../src/features/transactions/split.ts'),
  );
});

await test('a purchase has room for refunds up to what it cost', () => {
  const refund = (amount: number, change = {}) => ({ kind: 'refund', status: 'waiting', amount, transaction: { id: 't' }, ...change }) as never;
  assert.equal(refundRoom(1000, 't', []), 1000);
  assert.equal(refundRoom(1000, 't', [refund(700)]), 300);
  assert.equal(refundRoom(0.3, 't', [refund(0.1)]), 0.2);
  assert.equal(refundRoom(1000, 't', [refund(700), refund(500)]), 0);
  // Stopped ones, other kinds and other purchases take nothing.
  assert.equal(refundRoom(1000, 't', [refund(700, { status: 'closed' }), refund(200, { kind: 'reimbursement' }), refund(100, { transaction: { id: 'u' } })]), 1000);
});

finish();
