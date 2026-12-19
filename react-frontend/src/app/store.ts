import { combineReducers, configureStore } from '@reduxjs/toolkit';
import accounts from '../features/accounts/store/accountSlice';
import budgets, { saveBudgets } from '../features/budget/store/budgetSlice';
import categorySlice from '@/features/category/store/categorySlice';
import payees from '@/features/payees/store/payeeSlice';
import transactions from '@/features/transactions/store/transactionSlice';
import authSlice, { saveSession, sessionEnded, storedRefreshToken, tokenRefreshed } from '@/features/auth/store/authSlice';
import dashboardSlice from '@/features/dashboard/store/dashboardSlice';
import loans from '@/features/loans/store/loanSlice';
import tags from '@/features/tags/store/tagSlice';
import agent from '@/features/agent/store/agentSlice';
import reports, { saveTreatments } from '@/features/reports/store/reportSlice';
import jobs from '@/features/jobs/store/jobSlice';
import recurring from '@/features/recurring/store/recurringSlice';
import predictionReview from '@/features/predictionReview/store/predictionReviewSlice';
import { apiClient } from '@/utils';
import { appDataListener } from './middlewares';
import { keepLastVisit, withLastVisit } from './lastVisit';
import { reuseUnchanged } from './reuseUnchanged';

const slices = combineReducers({
  auth: authSlice,
  accounts: accounts,
  budgets: budgets,
  payees: payees,
  dashboard: dashboardSlice,
  categories: categorySlice,
  transactions: transactions,
  loans: loans,
  tags: tags,
  agent: agent,
  reports: reports,
  jobs: jobs,
  recurring: recurring,
  predictionReview: predictionReview,
});

// A reloaded transaction list is always new: the page takes that as its cue to
// refresh the totals and filter counts, which can change without the rows.
const reducer = reuseUnchanged(slices, ['transactions']);

export type RootState = ReturnType<typeof slices>;

export const store = configureStore({
  reducer,
  preloadedState: withLastVisit(reducer(undefined, { type: 'app/start' })),
  middleware: (getDefaultMiddleware) => getDefaultMiddleware().prepend(appDataListener.middleware),
});

apiClient.connect({
  accessToken: () => store.getState().auth.tokens?.accessToken,
  accessTokenExpiresAt: () => store.getState().auth.tokens?.expiresAt,
  refreshToken: () => storedRefreshToken() ?? store.getState().auth.tokens?.refreshToken,
  budgetId: () => store.getState().budgets.selectedBudget?.id,
  tokenRefreshed: (token) => store.dispatch(tokenRefreshed(token)),
  expired: () => {
    store.dispatch(sessionEnded());
    window.location.href = '/login';
  },
});

// What outlives a reload is saved here, so reducers stay free of storage.
let saved = store.getState();
store.subscribe(() => {
  const state = store.getState();
  // A grace response renews only this tab's access token. Saving its stale
  // refresh token would overwrite the one another tab just rotated.
  if (state.auth.user !== saved.auth.user || state.auth.tokens?.refreshToken !== saved.auth.tokens?.refreshToken) {
    saveSession(state.auth);
  }
  if (
    state.budgets.allBudgets !== saved.budgets.allBudgets ||
    state.budgets.selectedBudget !== saved.budgets.selectedBudget ||
    Boolean(state.auth.tokens) !== Boolean(saved.auth.tokens)
  ) {
    saveBudgets(state.budgets, Boolean(state.auth.tokens));
  }
  if (state.reports.groupTreatments !== saved.reports.groupTreatments) saveTreatments(state.reports.groupTreatments);
  saved = state;
});

keepLastVisit(store.getState, store.subscribe);

export type AppDispatch = typeof store.dispatch;
