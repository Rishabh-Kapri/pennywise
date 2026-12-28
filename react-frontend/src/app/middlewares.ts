import { createListenerMiddleware, isFulfilled, isPending, isRejected, type Middleware } from '@reduxjs/toolkit';
import { fetchAllAccounts } from '@/features/accounts/store/accountSlice';
import { setSelectedMonth } from '@/features/budget/store/budgetSlice';
import {
  fetchAllCategories,
  fetchAllCategoryGroups,
  fetchCategoryById,
  fetchInflowAmount,
  updateCategoryBudget,
} from '@/features/category/store/categorySlice';
import { fetchAllLoanMetadata } from '@/features/loans/store/loanSlice';
import { fetchAllPayees } from '@/features/payees/store/payeeSlice';
import { fetchAllTags } from '@/features/tags/store/tagSlice';
import { fetchAllTransaction } from '@/features/transactions/store/transactionSlice';
import type { AppDispatch, RootState } from './store';

/**
 * A thunk can finish after leaving its budget, even after switching back.
 * Drop both outcomes before reducers or listeners can act on them.
 */
export const guardRequests: Middleware<object, RootState> = ({ getState }) => {
  const visits = new Map<string, number>();
  return (next) => (action) => {
    if (isPending(action)) {
      visits.set(action.meta.requestId, getState().budgets.visit);
    } else if (isFulfilled(action) || isRejected(action)) {
      const visit = visits.get(action.meta.requestId);
      visits.delete(action.meta.requestId);
      if (visit !== undefined && visit !== getState().budgets.visit) return action;
    }
    return next(action);
  };
};

/**
 * Loads what every screen reads from the store: whenever the selected budget
 * is known or changes, the month changes, or a budgeted amount changes Ready
 * to Assign.
 */
export const appDataListener = createListenerMiddleware();
const startListening = appDataListener.startListening.withTypes<RootState, AppDispatch>();

/** Loads the selected budget's data. */
export function loadBudgetData(dispatch: AppDispatch, getState: () => RootState) {
  const { selectedBudget, selectedMonth } = getState().budgets;
  if (!selectedBudget) return;
  dispatch(fetchAllAccounts());
  // The accounts page loads one account's list into the same place.
  if (window.location.pathname !== '/accounts') dispatch(fetchAllTransaction());
  dispatch(fetchAllCategoryGroups(selectedMonth));
  dispatch(fetchAllCategories());
  dispatch(fetchInflowAmount());
  dispatch(fetchAllPayees());
  dispatch(fetchAllLoanMetadata());
  dispatch(fetchAllTags());
  const inflowCategoryId = selectedBudget.metadata?.inflowCategoryId;
  if (inflowCategoryId) dispatch(fetchCategoryById(inflowCategoryId));
}

startListening({
  // Includes selection by creation, joining, and a changed list on reload.
  predicate: (_, current, previous) => current.budgets.selectedBudget?.id !== previous.budgets.selectedBudget?.id,
  effect: (_, { dispatch, getState }) => loadBudgetData(dispatch, getState),
});

startListening({
  actionCreator: setSelectedMonth,
  effect: (action, { dispatch }) => {
    dispatch(fetchAllCategoryGroups(action.payload));
  },
});

startListening({
  actionCreator: updateCategoryBudget.fulfilled,
  effect: (_action, { dispatch }) => {
    dispatch(fetchInflowAmount());
  },
});
