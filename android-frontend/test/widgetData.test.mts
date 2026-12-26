import assert from 'node:assert';
import AsyncStorage from './stubs/asyncStorage.mjs';
import { failFor, finish, installFetch, okFor, test, type Responder } from './harness.mts';
import { loadAccountsState, loadBillsState, loadBudgetState, loadRecentState } from '../src/features/widgets/widgetData.ts';
import { isNewLink, widgetLink, widgetTarget } from '../src/features/widgets/widgetLinks.ts';
import { addDays, todayKey } from '../src/utils/date.ts';

const AUTH_KEY = 'pennywise_auth';
const BUDGET_KEY = 'pennywise_selected_budget_id';

const net = installFetch();

async function signedIn() {
  AsyncStorage.__mem.clear();
  await AsyncStorage.setItem(
    AUTH_KEY,
    JSON.stringify({
      user: { id: 'u1' },
      tokens: { accessToken: 'a', refreshToken: 'r', expiresAt: Date.now() + 600_000 }
    })
  );
  await AsyncStorage.setItem(BUDGET_KEY, 'budget-1');
  net.reset();
}

/** The loaders key group figures by the current month. */
const MONTH = `${new Date().getFullYear()}-${String(new Date().getMonth() + 1).padStart(2, '0')}`;

const inflow = (value: unknown): Responder => (url) =>
  url.includes('categories/inflow') ? { status: 200, body: value } : null;
const groups = (body: unknown): Responder => (url) =>
  url.includes('category-groups') ? { status: 200, body } : null;

// ---------------------------------------------------------------------------

await test('budget: signed out short-circuits before any request', async () => {
  AsyncStorage.__mem.clear();
  net.reset();
  const state = await loadBudgetState();
  assert.equal(state.kind, 'signedOut');
  assert.equal(net.calls.length, 0);
});

await test('budget: totals are summed across groups for the current month', async () => {
  await signedIn();
  net.respond(
    inflow(2500),
    groups([
      {
        name: 'Living',
        isSystem: false,
        budgeted: { [MONTH]: 1000 },
        activity: { [MONTH]: -400 },
        balance: { [MONTH]: 600 },
        categories: [{ name: 'Rent', balance: { [MONTH]: 600 }, activity: { [MONTH]: -400 } }]
      },
      {
        name: 'Fun',
        isSystem: false,
        budgeted: { [MONTH]: 500 },
        activity: { [MONTH]: -700 },
        balance: { [MONTH]: -200 },
        categories: [{ name: 'Dining', balance: { [MONTH]: -200 }, activity: { [MONTH]: -700 } }]
      }
    ])
  );

  const state = await loadBudgetState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  assert.equal(state.readyToAssign, 2500);
  assert.equal(state.assigned, 1500);
  assert.equal(state.available, 400);
  assert.equal(state.spent, 1100, 'activity is negative; spent is reported positive');
  assert.equal(state.overspentCount, 1, 'only the negative-balance category counts');
});

await test('budget: months with no data yield zeroes, not NaN', async () => {
  await signedIn();
  net.respond(
    inflow(0),
    groups([{ name: 'Empty', isSystem: false, budgeted: {}, activity: {}, balance: {}, categories: [] }])
  );

  const state = await loadBudgetState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  for (const value of [state.assigned, state.available, state.spent, state.readyToAssign]) {
    assert.ok(Number.isFinite(value), 'every total must be finite');
  }
  assert.equal(state.overspentCount, 0);
});

await test('budget: non-numeric inflow degrades to zero', async () => {
  await signedIn();
  net.respond(inflow(null), groups([]));
  const state = await loadBudgetState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  assert.equal(state.readyToAssign, 0);
});

await test('budget: server failure becomes an error state', async () => {
  await signedIn();
  net.respond(failFor('categories/inflow', 500, { error: 'boom' }), groups([]));
  const state = await loadBudgetState();
  assert.equal(state.kind, 'error');
});

await test('accounts: closed and deleted accounts are excluded', async () => {
  await signedIn();
  net.respond(
    okFor('accounts', [
      { name: 'Checking', balance: 1000, closed: false, deleted: false },
      { name: 'Card', balance: -250, closed: false, deleted: false },
      { name: 'Old', balance: 9999, closed: true, deleted: false },
      { name: 'Gone', balance: 5555, closed: false, deleted: true }
    ])
  );

  const state = await loadAccountsState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  assert.equal(state.accountCount, 2);
  assert.equal(state.total, 750);
  assert.equal(state.cash, 1000);
  assert.equal(state.debt, 250, 'debt is reported as a positive figure');
});

await test('accounts: missing balances are treated as zero', async () => {
  await signedIn();
  net.respond(okFor('accounts', [{ name: 'New', closed: false, deleted: false }]));
  const state = await loadAccountsState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  assert.equal(state.total, 0);
  assert.equal(state.accountCount, 1);
});

await test('accounts: non-array payload does not crash', async () => {
  await signedIn();
  net.respond(okFor('accounts', { error: 'weird' }));
  const state = await loadAccountsState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  assert.equal(state.accountCount, 0);
  assert.equal(state.total, 0);
});

await test('recent: rows are flattened with a signed amount', async () => {
  await signedIn();
  net.respond(
    okFor('transactions/normalized', {
      data: [
        { id: 't1', date: '2026-08-01', payeeName: 'Blue Tokai', categoryName: 'Dining', accountName: 'Card', inflow: null, outflow: 450 },
        { id: 't2', date: '2026-08-01', payeeName: 'Salary', categoryName: null, accountName: 'Checking', inflow: 90000, outflow: null }
      ]
    })
  );

  const state = await loadRecentState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  assert.equal(state.transactions.length, 2);
  assert.equal(state.transactions[0].amount, -450, 'outflow becomes negative');
  assert.equal(state.transactions[0].detail, 'Dining');
  assert.equal(state.transactions[1].amount, 90000);
  assert.equal(state.transactions[1].detail, 'Checking', 'falls back to account when uncategorised');
});

await test('recent: caps the row count', async () => {
  await signedIn();
  const many = Array.from({ length: 12 }, (_, i) => ({
    id: `t${i}`,
    date: '2026-08-01',
    payeeName: `P${i}`,
    accountName: 'Card',
    inflow: null,
    outflow: 10
  }));
  net.respond(okFor('transactions/normalized', { data: many }));

  const state = await loadRecentState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  assert.equal(state.transactions.length, 5);
});

await test('recent: missing payee and id are tolerated', async () => {
  await signedIn();
  net.respond(
    okFor('transactions/normalized', {
      data: [{ date: '2026-08-01', payeeName: '', accountName: 'Card', inflow: null, outflow: 10 }]
    })
  );

  const state = await loadRecentState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  assert.equal(state.transactions[0].payee, 'Unknown payee');
  assert.ok(state.transactions[0].id.length > 0, 'a key must always exist for the list');
});

await test('recent: missing data array does not crash', async () => {
  await signedIn();
  net.respond(okFor('transactions/normalized', {}));
  const state = await loadRecentState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  assert.deepEqual(state.transactions, []);
});

await test('bills: open bills and unpaid cards, soonest first, the total covering all of them', async () => {
  await signedIn();
  const day = (n: number) => addDays(todayKey(), n);
  const bill = (id: string, dueDate: string, amount: number, status = 'upcoming') => ({
    id, party: id, dueDate, amount, status, estimated: false, autopay: false
  });
  const card = (name: string, dueDate: string, remaining: number, status: string) => ({
    statementId: name, accountId: 'a', card: name, dueDate, total: 900, paid: 900 - remaining, remaining, newSpending: 0, status
  });
  net.respond(
    okFor('bills/cards', [card('Visa', day(1), 500, 'due'), card('Settled', day(0), 0, 'paid')]),
    okFor('bills', [
      bill('Rent', day(5), 1000),
      bill('Paid', day(0), 70, 'paid'),
      bill('Dropped', day(0), 80, 'dismissed'),
      { ...bill('Unread', '', 0), problem: "The PDF couldn't be read." },
      bill('Power', day(-2), 200, 'unconfirmed'),
      bill('Water', day(9), 30)
    ])
  );
  const state = await loadBillsState();
  assert.equal(state.kind, 'ready');
  if (state.kind !== 'ready') return;
  assert.deepEqual(state.due.map((r) => [r.name, r.when, r.amount, r.late]), [
    ['Power', 'Payment not seen yet', 200, true],
    ['Visa', 'Due tomorrow', 500, false],
    ['Rent', 'Due in 5 days', 1000, false]
  ]);
  assert.equal(state.count, 4);
  assert.equal(state.total, 1730);
});

await test('bills: a failed request is an error, not "nothing due"', async () => {
  await signedIn();
  net.respond(okFor('bills/cards', []), failFor('bills', 500, { error: 'boom' }));
  assert.equal((await loadBillsState()).kind, 'error');
});

await test('links: a widget link gives its target, the sign-in redirect and unknown ones give none', async () => {
  assert.equal(widgetTarget(widgetLink('scan-bill')), 'scan-bill');
  assert.notEqual(widgetLink('bills', 1), widgetLink('bills', 2));
  assert.equal(widgetTarget('dev.pennywise.cloud:/oauthredirect?code=x'), null);
  assert.equal(widgetTarget('dev.pennywise.cloud://widget/other'), null);
  assert.equal(widgetTarget(null), null);
});

await test('links: each link is new once, and an older one stays known after others', async () => {
  const [a, b] = [widgetLink('scan-bill', 1), widgetLink('bills', 2)];
  const first = isNewLink(a, null);
  const second = isNewLink(b, first.opened);
  assert.deepEqual([first.isNew, second.isNew], [true, true]);
  assert.equal(isNewLink(a, second.opened).isNew, false);
  assert.equal(isNewLink(a, 'not json').isNew, true);
});

finish();
