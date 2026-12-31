import assert from 'node:assert/strict';
import { summarizeCashFlow } from '../src/features/reports/cashFlow.ts';

const totals = { '2026-11': 2500, '2026-12': -2500 };
const summary = summarizeCashFlow({
  startMonth: '2026-11',
  endMonth: '2026-12',
  months: Object.keys(totals),
  income: { payees: [], totals: {} },
  spending: { totals, groups: [{
    categoryGroupId: 'g', name: 'Food', totals,
    categories: [{ categoryId: 'c', name: 'Groceries', amounts: totals }],
  }] },
  transfers: [],
  openingBalances: {},
}, {});
console.log('Monthly cash flow', summary.spendingMonthly, 'groups', summary.groups.length);
assert.equal(summary.spending, 0);
assert.deepEqual(summary.spendingMonthly, totals);
assert.equal(summary.groups.length, 1);
