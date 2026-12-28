import { combineReducers, configureStore, type UnknownAction } from '@reduxjs/toolkit';
import accounts from '../features/accounts/store/accountSlice';
import budgets, { loadSavedBudgets, saveBudgets, setSelectedBudget } from '../features/budget/store/budgetSlice';
import categorySlice from '@/features/category/store/categorySlice';
import payees from '@/features/payees/store/payeeSlice';
import transactions from '@/features/transactions/store/transactionSlice';
import authSlice, { sessionEnded, tokenRefreshed } from '@/features/auth/store/authSlice';
import { AUTH_STORAGE_KEY, loadSession, ownsSession, saveSession, storedRefreshToken } from '@/features/auth/store/session';
import dashboardSlice from '@/features/dashboard/store/dashboardSlice';
import loans from '@/features/loans/store/loanSlice';
import tags from '@/features/tags/store/tagSlice';
import agent from '@/features/agent/store/agentSlice';
import reports, { loadTreatments, saveTreatments } from '@/features/reports/store/reportSlice';
import jobs from '@/features/jobs/store/jobSlice';
import recurring from '@/features/recurring/store/recurringSlice';
import predictionReview from '@/features/predictionReview/store/predictionReviewSlice';
import { apiClient } from '@/utils';
import { appDataListener, guardRequests } from './middlewares';
import { clearLastVisit, keepLastVisit, withLastVisit } from './lastVisit';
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
const reduceSlices = reuseUnchanged(slices, ['transactions']);

export type RootState = ReturnType<typeof slices>;

const empty = slices(undefined, { type: 'app/start' });

// A change of session also invalidates the budget list. A change of budget
// keeps the list and preferences, but no records, drafts or loading flags.
function reducer(state: RootState = empty, action: UnknownAction): RootState {
  if (setSelectedBudget.match(action) && state.budgets.selectedBudget?.id === action.payload.id) return state;
  const next = reduceSlices(state, action);
  const sessionChanged = next.auth.sessionId !== state.auth.sessionId || sessionEnded.match(action);
  if (!sessionChanged && next.budgets.selectedBudget?.id === state.budgets.selectedBudget?.id) return next;
  return {
    ...empty,
    auth: next.auth,
    budgets: { ...(sessionChanged ? empty.budgets : next.budgets), visit: state.budgets.visit + 1 },
    reports: sessionChanged ? empty.reports : { ...empty.reports, groupTreatments: next.reports.groupTreatments },
  };
}

function restore(): RootState {
  const auth = { ...empty.auth, ...loadSession() };
  if (!auth.sessionId) return empty;
  return withLastVisit({
    ...empty,
    auth,
    budgets: loadSavedBudgets(auth.sessionId) ?? empty.budgets,
    reports: { ...empty.reports, groupTreatments: loadTreatments() },
  });
}

export const store = configureStore({
  reducer,
  preloadedState: restore(),
  middleware: (getDefaultMiddleware) => getDefaultMiddleware().prepend(guardRequests, appDataListener.middleware),
});

apiClient.connect({
  accessToken: () => store.getState().auth.tokens?.accessToken,
  accessTokenExpiresAt: () => store.getState().auth.tokens?.expiresAt,
  refreshToken: () => storedRefreshToken(store.getState().auth),
  sessionId: () => store.getState().auth.sessionId,
  visit: () => store.getState().budgets.visit,
  budgetId: () => store.getState().budgets.selectedBudget?.id,
  tokenRefreshed: (token) => store.dispatch(tokenRefreshed(token)),
  expired: () => store.dispatch(sessionEnded()),
});

// The old tab signs out locally. It must never erase another login's data.
function checkSession() {
  const { auth } = store.getState();
  if (auth.sessionId && !ownsSession(auth)) store.dispatch(sessionEnded());
}

window.addEventListener('storage', ({ key }) => {
  if (key === null || key === AUTH_STORAGE_KEY) checkSession();
});
window.addEventListener('pageshow', checkSession);

// What outlives a reload is saved here, so reducers stay free of storage.
let saved = store.getState();
store.subscribe(() => {
  const before = saved;
  const state = store.getState();
  saved = state;

  const sessionChanged = state.auth.sessionId !== before.auth.sessionId;
  if (sessionChanged || (state.budgets.visit !== before.budgets.visit && before.budgets.selectedBudget)) {
    delete window.__earlyAnswers;
  }
  const budgetsChanged = state.budgets.allBudgets !== before.budgets.allBudgets ||
    state.budgets.selectedBudget !== before.budgets.selectedBudget;
  const treatmentsChanged = state.reports.groupTreatments !== before.reports.groupTreatments;
  // A grace response only renews the access token. Do not overwrite another
  // tab's newer refresh token with the one we had before.
  const rotated = state.auth.tokens?.refreshToken !== before.auth.tokens?.refreshToken;
  if (!sessionChanged && !rotated && !budgetsChanged && !treatmentsChanged) return;
  if (before.auth.sessionId && !ownsSession(before.auth)) {
    checkSession();
    return;
  }

  if (sessionChanged) {
    clearLastVisit();
    clearPreferences();
  }
  if (sessionChanged || budgetsChanged) saveBudgets(state.budgets, state.auth.sessionId);
  if (sessionChanged || rotated) saveSession(state.auth);
  if (treatmentsChanged && !sessionChanged) saveTreatments(state.reports.groupTreatments);
});

function clearPreferences() {
  try {
    localStorage.removeItem('pennywise.reports.groupTreatments');
    localStorage.removeItem('pennywise.reconcile.collapsedGroups');
    localStorage.removeItem('pennywise.billAccount');
    for (const key of Object.keys(localStorage)) {
      if (key.startsWith('pennywise.dashboard.excludedAccounts.')) localStorage.removeItem(key);
    }
  } catch {
    // Storage is disabled.
  }
}

keepLastVisit(store.getState, store.subscribe);

export type AppDispatch = typeof store.dispatch;
