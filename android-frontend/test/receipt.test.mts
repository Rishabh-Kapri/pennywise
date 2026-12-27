import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { finish, test } from './harness.mts';
import { applyLabel, itemPath, partName, sharedNote, suggestedParts, type ReceiptPart } from '../src/features/transactions/receipt.ts';
import { splitProblem } from '../src/features/transactions/split.ts';

const suggest = (shared: number, ...parts: [string | null, number][]) => ({
  shared,
  parts: parts.map(([categoryId, amount]): ReceiptPart => ({ categoryId, amount, items: [] })),
});
const nameOf = (id: string) => ({ food: 'Groceries', home: 'Home' })[id];

await test('a suggestion fills the split editor, leaving unknown items to choose', async () => {
  const suggestion = suggest(0, ['food', 60], [null, 40]);
  assert.deepEqual(suggestedParts(suggestion), [
    { categoryId: 'food', amount: 60 },
    { categoryId: '', amount: 40 },
  ]);
  assert.equal(splitProblem(-100, suggestedParts(suggestion)), 'Choose a category for each part');
});

await test('the button names what it does, and goes once it is done', async () => {
  const two = suggest(0, ['food', 60], ['home', 40]);
  assert.equal(applyLabel(two, { categoryId: 'food' }, nameOf), 'Use this split');
  // saved parts carry the payment's sign and can be in another order
  const saved = [{ categoryId: 'home', amount: -40 }, { categoryId: 'food', amount: -60 }];
  assert.equal(applyLabel(two, { categoryId: 'food', categoryParts: saved }, nameOf), null);

  const one = suggest(0, ['food', 100]);
  assert.equal(applyLabel(one, { categoryId: 'home' }, nameOf), 'Use Groceries');
  assert.equal(applyLabel(one, { categoryId: 'food' }, nameOf), null);
  assert.equal(applyLabel(one, { categoryId: 'food', categoryParts: saved }, nameOf), 'Use Groceries');
  assert.equal(applyLabel(suggest(0, [null, 100]), { categoryId: 'food' }, nameOf), null);
});

await test('a part is named by its category, or by what it needs', async () => {
  const part = (categoryId: string | null, ...ask: boolean[]): ReceiptPart => ({ categoryId, amount: 1, items: ask.map((a) => ({ name: 'x', amount: 1, ask: a })) });
  assert.equal(partName(part('food', false), nameOf), 'Groceries');
  assert.equal(partName(part(null, true, true), nameOf), 'Choose a category');
  assert.equal(partName(part(null, true, false), nameOf), 'No matching category');
  assert.equal(itemPath('t1', { name: 'x', amount: 1, line: 3 }), 'transactions/t1/receipt/items/3');
});

await test('charges and discounts are named', async () => {
  assert.equal(sharedNote(suggest(40)), 'Includes ₹40 of charges, shared by price');
  assert.equal(sharedNote(suggest(-96.42)), 'Includes ₹96.42 of discounts, shared by price');
  assert.equal(sharedNote(suggest(0)), null);
});

await test('the web and Android apps carry the same rules', async () => {
  const read = (app: string) => readFileSync(new URL(`../../${app}/src/features/transactions/receipt.ts`, import.meta.url), 'utf8');
  assert.equal(read('react-frontend'), read('android-frontend'));
});

finish();
