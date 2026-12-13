import assert from 'node:assert';
import { finish, test } from './harness.mts';
import {
  EMPTY_FILTERS,
  countActiveFilters,
  hasActiveFilters,
  monthRange,
  transactionListQuery
} from '../src/features/transactions/filters.ts';

await test('no filters asks only for a page', async () => {
  assert.equal(hasActiveFilters(EMPTY_FILTERS), false);
  assert.equal(transactionListQuery(EMPTY_FILTERS), 'limit=30');
});

await test('filters use the names the API reads', async () => {
  const query = new URLSearchParams(
    transactionListQuery(
      {
        ...EMPTY_FILTERS,
        accountIds: ['a1', 'a2'],
        payeeIds: ['p1'],
        categoryIds: ['c1'],
        tagIds: ['t1'],
        note: '  rent ',
        dateFrom: '2026-11-01',
        dateTo: '2026-11-30',
        pendingOnly: true
      },
      { cursor: 'next', limit: 50 }
    )
  );
  assert.equal(query.get('accountId[]'), 'a1,a2');
  assert.equal(query.get('payeeId[]'), 'p1');
  assert.equal(query.get('categoryId[]'), 'c1');
  assert.equal(query.get('tagId[]'), 't1');
  assert.equal(query.get('note'), 'rent');
  assert.equal(query.get('startDate'), '2026-11-01');
  assert.equal(query.get('endDate'), '2026-11-30');
  assert.equal(query.get('status'), 'UNAPPROVED');
  assert.equal(query.get('cursor'), 'next');
  assert.equal(query.get('limit'), '50');
});

await test('a blank note is not a filter', async () => {
  assert.equal(hasActiveFilters({ ...EMPTY_FILTERS, note: '   ' }), false);
});

await test('each picked value counts once', async () => {
  assert.equal(countActiveFilters({ ...EMPTY_FILTERS, payeeIds: ['a', 'b'], dateFrom: '2026-01-01', pendingOnly: true }), 4);
});

await test('a month covers its first to last day', async () => {
  assert.deepEqual(monthRange('2026-02'), { dateFrom: '2026-02-01', dateTo: '2026-02-28' });
  assert.deepEqual(monthRange('2028-02'), { dateFrom: '2028-02-01', dateTo: '2028-02-29' });
  assert.deepEqual(monthRange('2026-12'), { dateFrom: '2026-12-01', dateTo: '2026-12-31' });
});

finish();
