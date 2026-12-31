import { fetchAllBudgets } from '@/features/budget/store/budgetSlice';
import { fetchDashboardActivity, fetchDashboardCashFlow } from '@/features/dashboard/store/dashboardSlice';
import { fetchPayeeRules, fetchPayeeStats } from '@/features/payees/store/payeeSlice';
import { fetchCashFlowReport } from '@/features/reports/store/reportSlice';
import { fetchAllTransaction } from '@/features/transactions/store/transactionSlice';
import { loadBudgetData } from './middlewares';
import { preloadCurrentPage } from './pages';
import { openingAccountId } from './startupRequests';
import { store, type AppDispatch } from './store';

let startupBudgets: { sessionId: string | null; request: Promise<unknown> } | null = null;
/** The page `startApp` loaded everything for, until that page asks. */
const started = new Map<'dashboard' | 'payees', number>();

/** True once, for the page that `startApp` already loaded everything for. */
export const takeStarted = (page: 'dashboard' | 'payees') =>
  started.get(page) === store.getState().budgets.visit && started.delete(page);

/**
 * Loads what only the open page shows. Its requests are already out
 * (`early.ts`), so the first render usually has the server's figures.
 */
function startPage() {
  const { budgets, reports } = store.getState();
  const path = window.location.pathname;
  if (path === '/' || path === '/dashboard') {
    started.set('dashboard', budgets.visit);
    void store.dispatch(fetchDashboardActivity(budgets.selectedMonth));
    void store.dispatch(fetchDashboardCashFlow(budgets.selectedMonth));
  } else if (path === '/payees') {
    // `loadBudgetData` has the payees themselves.
    started.set('payees', budgets.visit);
    void store.dispatch(fetchPayeeStats());
    void store.dispatch(fetchPayeeRules());
  } else if (path === '/reports') {
    void store.dispatch(fetchCashFlowReport({ range: reports.range, filters: reports.filters }));
  } else if (path === '/accounts') {
    const accountId = openingAccountId(budgets.selectedBudget?.id ?? '');
    if (accountId) void store.dispatch(fetchAllTransaction({ accountIds: [accountId] }));
  }
}

/**
 * Starts, before React renders, what a visit always needs: the page's code
 * and, for a signed-in user, the budgets. When the budget is known from the
 * last visit its data loads alongside instead of after. Resolves when the
 * page's code is there.
 */
export function startApp(): Promise<unknown> {
  const { auth, budgets } = store.getState();
  const page = preloadCurrentPage(Boolean(auth.tokens));
  if (!auth.tokens) return page;
  if (budgets.isRestored) {
    loadBudgetData(store.dispatch, store.getState);
    startPage();
  }
  startupBudgets = { sessionId: auth.sessionId, request: store.dispatch(fetchAllBudgets()) };
  return page;
}

/** Loads the budgets for `Layout`, joining the load from `startApp` the first time. */
export function loadBudgets(dispatch: AppDispatch): Promise<unknown> {
  const joined = startupBudgets;
  startupBudgets = null;
  return joined?.sessionId === store.getState().auth.sessionId ? joined.request : dispatch(fetchAllBudgets());
}
