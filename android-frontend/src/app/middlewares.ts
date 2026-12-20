import type { Middleware } from '@reduxjs/toolkit';
import { fetchAllAccounts } from '../features/accounts/store/accountSlice';
import { hydrateAuth } from '../features/auth/store/authSlice';
import { fetchAllBudgets, setSelectedBudget, setSelectedMonth } from '../features/budget/store/budgetSlice';
import { fetchAllCategoryGroups, fetchCategoryById, fetchInflowAmount, moveMoney, updateCategoryBudget } from '../features/category/store/categorySlice';
import { fetchAllLoanMetadata } from '../features/loans/store/loanSlice';
import { fetchAllPayees } from '../features/payees/store/payeeSlice';
import { fetchAllTags } from '../features/tags/store/tagSlice';
import {
  createTransaction,
  deleteTransactionById,
  fetchAllTransactions,
  updateTransaction
} from '../features/transactions/store/transactionSlice';
import { refreshWidgets, SPEND_SENSITIVE_WIDGETS } from '../features/widgets/refresh';
import { reloadApp } from '../utils/reloadApp';
import { saveBudgets, saveSelectedBudgetId } from '../utils/storage';
import type { AppDispatch, RootState } from './store';

function loadBudgetData(dispatch: AppDispatch, { selectedBudget, selectedMonth }: RootState['budgets']) {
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

  if (hydrateAuth.fulfilled.match(action)) {
    // The last launch's budget is known, so its data needn't wait for the budget list.
    if (budgets.isRestored) loadBudgetData(dispatch, budgets);
  } else if (fetchAllBudgets.fulfilled.match(action) && before.isRestored) {
    const selectedId = budgets.selectedBudget?.id;
    if (selectedId && selectedId !== before.selectedBudget?.id) {
      // Another device switched budgets since. Start over rather than let the
      // old budget's answers, still on their way, mix with the new one's.
      void saveBudgets(budgets.allBudgets, selectedId)
        .then(reloadApp)
        .catch(() => loadBudgetData(dispatch, budgets));
    }
  } else if (fetchAllBudgets.fulfilled.match(action) || setSelectedBudget.match(action)) {
    loadBudgetData(dispatch, budgets);
  }

  return result;
};

/**
 * Mirrors the selected budget into AsyncStorage. Background tasks (widgets, the
 * location snap) have no Redux store, so this is the only way they can know
 * which budget to send as `x-budget-id`. Fire-and-forget: a failed write must
 * not interfere with the action being dispatched.
 */
export const budgetPersistenceMiddleware: Middleware = (store) => {
  // Every dispatched action passes through here, so only touch storage when the
  // id actually changes rather than writing on each one.
  let lastWritten: string | null = null;
  let lastBudgets: RootState['budgets'] | null = null;

  return (next) => (action) => {
    const result = next(action);
    const { auth, budgets } = store.getState() as RootState;
    const budgetId = budgets.selectedBudget?.id ?? null;
    if (
      budgetId &&
      auth.isAuthenticated &&
      (budgets.allBudgets !== lastBudgets?.allBudgets || budgets.selectedBudget !== lastBudgets?.selectedBudget)
    ) {
      lastBudgets = budgets;
      void saveBudgets(budgets.allBudgets, budgetId).catch(() => undefined);
    }
    if (budgetId && budgetId !== lastWritten) {
      lastWritten = budgetId;
      void saveSelectedBudgetId(budgetId).catch(() => undefined);
    }
    return result;
  };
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
