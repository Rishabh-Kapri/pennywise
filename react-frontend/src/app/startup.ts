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
let startedPage: { page: 'dashboard' | 'payees'; visit: number } | null = null;

/** Loads the figures only the dashboard shows, when the visit opens on it. */
function startDashboard() {
  const { budgets, dashboard } = store.getState();
  const { selectedBudget, selectedMonth } = budgets;
  const path = window.location.pathname;
  // Already requested, by this function or by the page itself.
  if (dashboard.activityRequestId) return;
  if (!selectedBudget || (path !== '/' && path !== '/dashboard')) return;
  startedPage = { page: 'dashboard', visit: budgets.visit };
  void store.dispatch(fetchDashboardActivity());
  void store.dispatch(fetchDashboardCashFlow(selectedMonth));
}

/**
 * Loads what the other pages open with. Their requests are already out
 * (`early.ts`), so the first render usually has the server's figures.
 */
function startPage() {
  const { budgets, reports } = store.getState();
  const budgetId = budgets.selectedBudget?.id;
  if (!budgetId) return;
  switch (window.location.pathname) {
    case '/accounts': {
      const accountId = openingAccountId(budgetId);
      if (accountId) void store.dispatch(fetchAllTransaction({ accountIds: [accountId] }));
      break;
    }
    case '/payees':
      // `loadBudgetData` has the payees themselves.
      startedPage = { page: 'payees', visit: budgets.visit };
      void store.dispatch(fetchPayeeStats());
      void store.dispatch(fetchPayeeRules());
      break;
    case '/reports':
      void store.dispatch(fetchCashFlowReport({ range: reports.range, filters: reports.filters }));
      break;
  }
}

/** True once, for the page that `startApp` already loaded everything for. */
export function takeStarted(page: 'dashboard' | 'payees'): boolean {
  if (startedPage?.page !== page || startedPage.visit !== store.getState().budgets.visit) return false;
  startedPage = null;
  return true;
}

/**
 * Starts, before React renders, what a visit always needs: the page's code
 * and, for a signed-in user, the budgets. When the budget is known from the
 * last visit its data loads alongside instead of after. Resolves when the
 * page's code is there.
 */
export function startApp(): Promise<unknown> {
  const { auth, budgets } = store.getState();
  const signedIn = Boolean(auth.tokens);
  const page = preloadCurrentPage(signedIn);
  if (!signedIn) return page;
  if (budgets.isRestored) {
    loadBudgetData(store.dispatch, store.getState);
    startDashboard();
    startPage();
  }
  const request = store.dispatch(fetchAllBudgets());
  startupBudgets = { sessionId: auth.sessionId, request };
  void request.then(() => {
    if (store.getState().auth.sessionId === auth.sessionId) startDashboard();
  });
  return page;
}

/** Loads the budgets for `Layout`, joining the load from `startApp` the first time. */
export function loadBudgets(dispatch: AppDispatch): Promise<unknown> {
  const started = startupBudgets;
  startupBudgets = null;
  return started?.sessionId === store.getState().auth.sessionId ? started.request : dispatch(fetchAllBudgets());
}
