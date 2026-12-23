import type { Reducer, UnknownAction } from '@reduxjs/toolkit';
import { AppState } from 'react-native';
import { hydrateAuth } from '../features/auth/store/authSlice';
import { LoadingState } from '../utils/constants';
import { getCurrentMonthKey } from '../utils/date';
import { clearLastVisit, saveLastVisit, type LastVisit } from '../utils/storage';
import type { RootState } from './store';

// What the app last showed, kept in AsyncStorage so the next launch opens with
// figures instead of blanks while the server's answers are on their way. Each
// slice here reloads at launch, so what's drawn from it is replaced within
// moments. Cleared with the session.

/** Increase this when the shape of a saved slice changes: an older save is then ignored. */
const SHAPE = 1;
/** Long enough for a burst of loads or edits to end. */
const SAVE_DELAY_MS = 2000;
/** The list's first page; the rest loads as it's scrolled. */
const SAVED_TRANSACTIONS = 30;

type Slices = Partial<{ [K in keyof RootState]: Partial<RootState[K]> }>;

/** Adds the last visit's data to what `reducer` makes of a restored session, when it was for the same budget. */
export function withLastVisit<S extends RootState, A extends UnknownAction, P>(reducer: Reducer<S, A, P>): Reducer<S, A, P> {
  return (state, action) => {
    const next = reducer(state, action);
    if (!hydrateAuth.fulfilled.match(action)) return next;
    const visit = action.payload.lastVisit;
    if (!next.budgets.isRestored || visit?.shape !== SHAPE || visit.budgetId !== next.budgets.selectedBudget?.id) return next;
    const slices = { ...(visit.slices as Slices) };
    if (visit.month !== getCurrentMonthKey()) {
      delete slices.categories;
      delete slices.dashboard;
    }
    const restored = Object.entries(slices).map(([name, data]) => [name, { ...next[name as keyof RootState], ...data }]);
    return { ...next, ...Object.fromEntries(restored) };
  };
}

function snapshot(state: RootState): LastVisit | null {
  const { selectedBudget, selectedMonth, isRestored } = state.budgets;
  // Until the server has confirmed the budget, the saved copy is the better one.
  if (!state.auth.isAuthenticated || !selectedBudget?.id || isRestored) return null;
  const month = getCurrentMonthKey();
  const { accounts, categories, dashboard, transactions } = state;
  const slices: Slices = {};
  if (accounts.allAccounts.length > 0) {
    const { allAccounts, budgetAccounts, trackingAccounts, loanAccounts } = accounts;
    slices.accounts = { allAccounts, budgetAccounts, trackingAccounts, loanAccounts };
  }
  if (selectedMonth === month && categories.loading === LoadingState.SUCCESS && categories.inflowLoaded) {
    const { allCategoryGroups, inflowAmount, inflowLoaded } = categories;
    slices.categories = { allCategoryGroups, inflowAmount, inflowLoaded };
  }
  if (dashboard.cashFlow?.endMonth === month && dashboard.activityStart) {
    const { activity, activityTruncated, activityStart, cashFlow, cashFlowMonth } = dashboard;
    slices.dashboard = { activity, activityTruncated, activityStart, cashFlow, cashFlowMonth };
  }
  if (transactions.transactions.length > 0) {
    slices.transactions = { transactions: transactions.transactions.slice(0, SAVED_TRANSACTIONS) };
  }
  return { shape: SHAPE, budgetId: selectedBudget.id, month, slices };
}

/** Saves the visit a moment after its data changes, and when the app is left. */
export function keepLastVisit(getState: () => RootState, subscribe: (listener: () => void) => void) {
  let saved = getState();
  let timer: ReturnType<typeof setTimeout> | undefined;

  const save = () => {
    clearTimeout(timer);
    timer = undefined;
    const state = getState();
    saved = state;
    const visit = snapshot(state);
    if (visit) void saveLastVisit(visit).catch(() => undefined);
  };

  subscribe(() => {
    const state = getState();
    if (!state.auth.isAuthenticated) {
      clearTimeout(timer);
      timer = undefined;
      // A save already on its way could land after sign-out has cleared storage.
      if (saved.auth.isAuthenticated) void clearLastVisit().catch(() => undefined);
      saved = state;
      return;
    }
    if (
      timer === undefined &&
      (state.accounts !== saved.accounts || state.categories !== saved.categories || state.dashboard !== saved.dashboard || state.transactions !== saved.transactions || state.budgets !== saved.budgets)
    ) {
      timer = setTimeout(save, SAVE_DELAY_MS);
    }
  });
  AppState.addEventListener('change', (status) => {
    if (status !== 'active' && timer !== undefined) save();
  });
}
