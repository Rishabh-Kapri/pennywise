import { combineReducers, configureStore, type UnknownAction } from '@reduxjs/toolkit';
import accounts from '../features/accounts/store/accountSlice';
import agent from '../features/agent/store/agentSlice';
import auth, { hydrateAuth } from '../features/auth/store/authSlice';
import budgets from '../features/budget/store/budgetSlice';
import categories from '../features/category/store/categorySlice';
import dashboard from '../features/dashboard/store/dashboardSlice';
import jobs from '../features/jobs/store/jobSlice';
import loans from '../features/loans/store/loanSlice';
import payees from '../features/payees/store/payeeSlice';
import predictionReview from '../features/predictionReview/store/predictionReviewSlice';
import recurring from '../features/recurring/store/recurringSlice';
import reports from '../features/reports/store/reportSlice';
import tags from '../features/tags/store/tagSlice';
import transactions from '../features/transactions/store/transactionSlice';
import { apiClient } from '../utils/api';
import { keepLastVisit, withLastVisit } from './lastVisit';
import { reuseUnchanged } from './reuseUnchanged';
import {
  requestScopeMiddleware,
  budgetPersistenceMiddleware,
  budgetUpdateMiddleware,
  dataFetchMiddleware,
  dateChangeMiddleware,
  reloadMiddleware,
  widgetRefreshMiddleware
} from './middlewares';
import { smsSignOutMiddleware } from '../features/sms/smsSignOut';

const slices = combineReducers({
  // Advanced by rootReducer even when returning to the same account or budget.
  scope: (state = { session: 0, budget: 0 }) => state,
  accounts,
  agent,
  auth,
  budgets,
  categories,
  dashboard,
  jobs,
  loans,
  payees,
  predictionReview,
  recurring,
  reports,
  tags,
  transactions
});

export type RootState = ReturnType<typeof slices>;

const empty = slices(undefined, { type: '@@init' });

function rootReducer(state: RootState | undefined, action: UnknownAction): RootState {
  const next = slices(state, action);
  if (!state || next === state) return next;
  const sessionChanged = state.auth.isAuthenticated !== next.auth.isAuthenticated || state.auth.user?.id !== next.auth.user?.id;
  if (!sessionChanged && state.budgets.selectedBudget?.id === next.budgets.selectedBudget?.id) return next;

  // Reset every budget-owned slice in the same dispatch as the switch. Keep
  // the boot flag, and let withLastVisit restore a matching startup snapshot.
  return {
    ...empty,
    auth: next.auth,
    budgets: sessionChanged && !hydrateAuth.fulfilled.match(action) ? empty.budgets : next.budgets,
    scope: { session: state.scope.session + Number(sessionChanged), budget: state.scope.budget + 1 }
  };
}

export const store = configureStore({
  reducer: withLastVisit(reuseUnchanged(rootReducer)),
  middleware: (getDefaultMiddleware) =>
    getDefaultMiddleware({
      serializableCheck: false
    }).concat([
      requestScopeMiddleware,
      dataFetchMiddleware,
      reloadMiddleware,
      dateChangeMiddleware,
      budgetUpdateMiddleware,
      budgetPersistenceMiddleware,
      smsSignOutMiddleware,
      widgetRefreshMiddleware
    ]),
  devTools: true
});

apiClient.setGetState(store.getState);
apiClient.setDispatch(store.dispatch);
keepLastVisit(store.getState, store.subscribe);

export type AppDispatch = typeof store.dispatch;
