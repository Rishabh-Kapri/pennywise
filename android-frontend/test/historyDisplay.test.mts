import assert from 'node:assert/strict';
import { test, finish } from './harness.mts';
import { changeDetails, summarize } from '../src/features/budget/historyDisplay.ts';

const names = new Map([['owner', 'Sam']]);
const set = (from: unknown, to: unknown) => ({ type: 'set' as const, from, to });

await test('notes show the actual edit without empty tag changes', async () => {
  const row = changeDetails(
    {
      label: 'Maa · 2026-12-21',
      fields: {
        tag_ids: set(null, []),
        note: set('', 'Cover'),
      },
    },
    names,
  );
  assert.equal(row.label, 'Maa · 21 Dec 2026');
  assert.deepEqual(row.fields, ['Added note “Cover”']);
  assert.equal(summarize('UPDATE_TRANSACTION', [row]).summary, row.fields[0]);
});

await test('ownership batches get one summary with legible per-account counts', async () => {
  const rows = ['Savings', 'Cash'].map((label) =>
    changeDetails(
      {
        label,
        fields: {
          owners: set([], ['owner']),
          past_entries: set(null, '1272'),
        },
      },
      names,
    ),
  );
  assert.equal(summarize('SET_ACCOUNT_OWNERS', rows).summary, '2 accounts · Assigned to Sam');
  assert.equal(rows[0].fields[1], '1,272 past entries updated');
  rows[1].fields[0] = 'Assigned to someone else';
  assert.equal(summarize('SET_ACCOUNT_OWNERS', rows).summary, '2 accounts');
});

await test('undo explicitly identifies fields to clear and preserves paise', async () => {
  const row = changeDetails(
    {
      label: 'Shop',
      fields: {
        note: set(null, null),
        tag_ids: set(null, []),
        amount: set(null, -15.25),
      },
    },
    names,
    true,
  );
  assert.deepEqual(row.fields, ['Clear note', 'Clear tags', 'Amount · −₹15.25']);
});

await test('a split reads as categories and amounts', async () => {
  const parts = [
    { categoryId: 'a', amount: -4200 },
    { categoryId: 'b', amount: -1800 },
  ];
  const named = new Map([['a', 'Tools'], ['b', 'Groceries']]);
  assert.deepEqual(changeDetails({ label: 'Shop', fields: { category_parts: set(null, parts) } }, named).fields, [
    'Split · Tools ₹4,200, Groceries ₹1,800',
  ]);
  assert.deepEqual(changeDetails({ label: 'Shop', fields: { category_parts: set(parts, null) } }, named).fields, [
    'Split removed · Tools ₹4,200, Groceries ₹1,800',
  ]);
});

finish();
