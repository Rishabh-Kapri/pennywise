import { fetchAllBudgets } from '@/features/budget/store/budgetSlice';
import { fetchDashboardActivity, fetchDashboardCashFlow } from '@/features/dashboard/store/dashboardSlice';
import { loadBudgetData } from './middlewares';
import { preloadCurrentPage } from './pages';
import { store, type AppDispatch } from './store';

let startupBudgets: Promise<unknown> | null = null;
let dashboardStarted = false;

/** Loads the figures only the dashboard shows, when the visit opens on it. */
function startDashboard() {
  const { budgets, dashboard } = store.getState();
  const { selectedBudget, selectedMonth } = budgets;
  const path = window.location.pathname;
  // Already requested, by this function or by the page itself.
  if (dashboard.activityRequestId) return;
  if (!selectedBudget || (path !== '/' && path !== '/dashboard')) return;
  dashboardStarted = true;
  void store.dispatch(fetchDashboardActivity());
  void store.dispatch(fetchDashboardCashFlow(selectedMonth));
}

/** True once, for the dashboard that `startApp` already loaded everything for. */
export function takeStartedDashboard(): boolean {
  const started = dashboardStarted;
  dashboardStarted = false;
  return started;
}

/**
 * Starts, before React renders, what a visit always needs: the page's code
 * and, for a signed-in user, the budgets. When the budget is known from the
 * last visit its data loads alongside instead of after.
 */
export function startApp() {
  const { auth, budgets } = store.getState();
  const signedIn = Boolean(auth.tokens);
  preloadCurrentPage(signedIn);
  if (!signedIn) return;
  if (budgets.isRestored) {
    loadBudgetData(store.dispatch, store.getState);
    startDashboard();
  }
  startupBudgets = store.dispatch(fetchAllBudgets());
  void startupBudgets.then(startDashboard);
}

/** Loads the budgets for `Layout`, joining the load from `startApp` the first time. */
export function loadBudgets(dispatch: AppDispatch): Promise<unknown> {
  const started = startupBudgets;
  startupBudgets = null;
  return started ?? dispatch(fetchAllBudgets());
}
