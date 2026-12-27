import { isAnyOf, isFulfilled, isPending, isRejected, type Middleware } from '@reduxjs/toolkit';
import { AppState } from 'react-native';
import { fetchAllAccounts } from '../features/accounts/store/accountSlice';
import { hydrateAuth } from '../features/auth/store/authSlice';
import { createBudget, fetchAllBudgets, setSelectedBudget, setSelectedMonth } from '../features/budget/store/budgetSlice';
import { fetchAllCategoryGroups, fetchCategoryById, fetchInflowAmount, moveMoney, updateCategoryBudget } from '../features/category/store/categorySlice';
import { fetchAllLoanMetadata } from '../features/loans/store/loanSlice';
import { fetchAllPayees } from '../features/payees/store/payeeSlice';
import { fetchAllTags } from '../features/tags/store/tagSlice';
import {
  clearTransactionVersions,
  createTransaction,
  deleteTransactionById,
  fetchAllTransactions,
  updateTransaction
} from '../features/transactions/store/transactionSlice';
import { refreshWidgets, SPEND_SENSITIVE_WIDGETS } from '../features/widgets/refresh';
import { resetDevicePushToken } from '../features/notifications/push';
import { clearSmsForUser } from '../features/sms/smsForwarder';
import { clearAuthFromStorage, clearSavedBudget, saveBudgets, saveSelectedBudgetId } from '../utils/storage';
import type { AppDispatch, RootState } from './store';

// Drop both results and errors before they reach reducers or trigger retries.
// A token refresh belongs to the session and can outlive a budget switch.
export const requestScopeMiddleware: Middleware = (store) => {
  const pending = new Map<string, number>();
  return (next) => (action) => {
    const { scope } = store.getState() as RootState;
    if (isPending(action) || isFulfilled(action) || isRejected(action)) {
      const revision = action.type.startsWith('auth/') ? scope.session : scope.budget;
      const { requestId, requestStatus } = action.meta;
      if (requestStatus === 'pending') pending.set(requestId, revision);
      else {
        const started = pending.get(requestId);
        pending.delete(requestId);
        if (started !== undefined && started !== revision) return action;
      }
    }
    return next(action);
  };
};

function loadBudgetData(dispatch: AppDispatch, { selectedBudget, selectedMonth }: RootState['budgets']) {
  if (!selectedBudget?.id) return;
  dispatch(fetchAllAccounts());
  dispatch(fetchAllTransactions());
  if (selectedMonth) dispatch(fetchAllCategoryGroups(selectedMonth));
  dispatch(fetchInflowAmount());
  dispatch(fetchAllPayees());
  dispatch(fetchAllLoanMetadata());
  dispatch(fetchAllTags());
  if (selectedBudget?.metadata?.inflowCategoryId) {
    dispatch(fetchCategoryById(selectedBudget.metadata.inflowCategoryId));
  }
}

export const dataFetchMiddleware: Middleware = (store) => (next) => (action) => {
  const before = (store.getState() as RootState).budgets;
  const result = next(action);
  const dispatch = store.dispatch as AppDispatch;
  const budgets = (store.getState() as RootState).budgets;

  // A restored budget was already loaded in parallel with GET /budgets.
  // If the server picks a different one, start its load in the new scope.
  if (
    (hydrateAuth.fulfilled.match(action) && budgets.isRestored) ||
    (fetchAllBudgets.fulfilled.match(action) && (!before.isRestored || before.selectedBudget?.id !== budgets.selectedBudget?.id)) ||
    createBudget.fulfilled.match(action) ||
    setSelectedBudget.match(action)
  ) {
    loadBudgetData(dispatch, budgets);
  }

  return result;
};

/** Waits before each new try at a load that failed; after the last, the user has to pull or come back. */
const RETRY_DELAYS_MS = [3_000, 10_000, 30_000];
/** Away for longer than this, the figures are loaded again on return. */
const STALE_AFTER_MS = 60_000;

const loadFailed = isAnyOf(
  fetchAllBudgets.rejected,
  fetchAllAccounts.rejected,
  fetchAllTransactions.rejected,
  fetchAllCategoryGroups.rejected
);

/**
 * Loads the budget again after a failed load and when the app comes back.
 * Android keeps the app alive for hours, so without this one bad start left it
 * empty every time it was opened.
 */
export const reloadMiddleware: Middleware = (store) => {
  const dispatch = store.dispatch as AppDispatch;
  let failed = false;
  let retries = 0;
  let leftAt: number | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;

  const reload = () => {
    clearTimeout(timer);
    timer = undefined;
    failed = false;
    const { auth, budgets } = store.getState() as RootState;
    if (!auth.isAuthenticated) return;
    // also loads the budget's data, unless the selection was only restored
    if (!budgets.selectedBudget || budgets.isRestored) dispatch(fetchAllBudgets());
    if (budgets.selectedBudget) loadBudgetData(dispatch, budgets);
  };

  AppState.addEventListener('change', (status) => {
    if (status === 'background') {
      leftAt = Date.now();
      clearTimeout(timer);
      timer = undefined;
    } else if (status === 'active' && leftAt !== null) {
      const stale = Date.now() - leftAt > STALE_AFTER_MS;
      leftAt = null;
      retries = 0;
      if (failed || stale) reload();
    }
  });

  return (next) => (action) => {
    const { scope } = store.getState() as RootState;
    const result = next(action);
    if (scope !== (store.getState() as RootState).scope) {
      clearTimeout(timer);
      timer = undefined;
      failed = false;
      retries = 0;
    }
    // List scrolling retries just this page, retaining all previous pages.
    if (fetchAllTransactions.rejected.match(action) && action.meta.arg?.cursor) return result;
    if (loadFailed(action)) {
      failed = true;
      if (timer === undefined && leftAt === null && retries < RETRY_DELAYS_MS.length) {
        timer = setTimeout(reload, RETRY_DELAYS_MS[retries++]);
      }
    }
    return result;
  };
};

/**
 * Mirrors the selected budget into AsyncStorage. Background tasks (widgets, the
 * location snap) have no Redux store, so this is the only way they can know
 * which budget to send as `x-budget-id`. Fire-and-forget: a failed write must
 * not interfere with the action being dispatched.
 */
export const budgetPersistenceMiddleware: Middleware = (store) => (next) => (action) => {
  const before = store.getState() as RootState;
  const result = next(action);
  const { auth, budgets, scope } = store.getState() as RootState;
  const budgetId = budgets.selectedBudget?.id;

  if (scope !== before.scope) clearTransactionVersions();
  if (before.auth.isAuthenticated && !auth.isAuthenticated) {
    resetDevicePushToken();
    if (before.auth.user) void clearSmsForUser(before.auth.user.id).catch(() => undefined);
    void clearAuthFromStorage().then(() => refreshWidgets(SPEND_SENSITIVE_WIDGETS)).catch(() => undefined);
  } else if (auth.isAuthenticated && budgetId) {
    if (budgets.allBudgets !== before.budgets.allBudgets || budgets.selectedBudget !== before.budgets.selectedBudget) {
      void saveBudgets(budgets.allBudgets, budgetId).catch(() => undefined);
    }
    if (scope !== before.scope) {
      void saveSelectedBudgetId(budgetId).then(() => refreshWidgets(SPEND_SENSITIVE_WIDGETS)).catch(() => undefined);
    }
  } else if (before.budgets.selectedBudget) {
    void clearSavedBudget().then(() => refreshWidgets(SPEND_SENSITIVE_WIDGETS)).catch(() => undefined);
  }
  return result;
};

export const dateChangeMiddleware: Middleware = (store) => (next) => (action) => {
  const result = next(action);
  if (setSelectedMonth.match(action)) {
    (store.dispatch as AppDispatch)(fetchAllCategoryGroups(action.payload));
  }
  return result;
};

export const budgetUpdateMiddleware: Middleware = (store) => (next) => (action) => {
  const result = next(action);
  if (updateCategoryBudget.fulfilled.match(action)) {
    (store.dispatch as AppDispatch)(fetchInflowAmount());
  }
  return result;
};

/**
 * Redraws the spend-sensitive home-screen widgets after anything that changes
 * what they show. Without this they would only refresh on Android's 30-minute
 * schedule, so buying a coffee would not reach the "watch" widget until long
 * after it mattered.
 *
 * Fire-and-forget: the mutation has already succeeded, and a widget redraw must
 * never fail the action that triggered it.
 */
export const widgetRefreshMiddleware: Middleware = () => (next) => (action) => {
  const result = next(action);

  const changesSpending =
    createTransaction.fulfilled.match(action) ||
    updateTransaction.fulfilled.match(action) ||
    deleteTransactionById.fulfilled.match(action) ||
    moveMoney.fulfilled.match(action) ||
    updateCategoryBudget.fulfilled.match(action);

  if (changesSpending) {
    void refreshWidgets(SPEND_SENSITIVE_WIDGETS).catch(() => undefined);
  }

  return result;
};
