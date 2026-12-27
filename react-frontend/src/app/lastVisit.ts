import { ownsSession } from '@/features/auth/store/session';
import { hasActiveReportFilters } from '@/features/reports/types/report.types';
import type { RootState } from './store';
import { clearOpeningAccount, TRANSACTIONS_PAGE_SIZE } from './startupRequests';
import { getCurrentMonthKey } from '@/utils/date.utils';
import { LoadingState } from '@/utils/common.constants';

/**
 * What the last visit showed, kept in localStorage so the next one draws it at
 * once while the server's answers are on their way. Every slice here reloads
 * at app start, so what's drawn from it is replaced within moments. Cleared
 * with the session.
 */
const STORAGE_KEY = 'pennywise_last_visit';

type LastVisit = {
  /** This file's built URL, which changes with the code: an old shape is never restored. */
  build: string;
  sessionId: string;
  budgetId: string;
  month: string;
  state: { [K in keyof RootState]?: Partial<RootState[K]> };
};

const BUILD = import.meta.url;

/** `initial` with the last visit's data in it, when that was for the same budget. */
export function withLastVisit(initial: RootState): RootState {
  const { isRestored, selectedBudget } = initial.budgets;
  if (!isRestored || !initial.auth.tokens) return initial;
  try {
    const saved = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? 'null') as LastVisit | null;
    if (!saved || saved.sessionId !== initial.auth.sessionId || saved.build !== BUILD || saved.budgetId !== selectedBudget?.id) return initial;
    const state = { ...saved.state };
    if (saved.month !== getCurrentMonthKey()) {
      delete state.categories;
      delete state.dashboard;
      delete state.reports;
    }
    const slices = Object.entries(state).map(([name, data]) => [
      name,
      { ...initial[name as keyof RootState], ...data },
    ]);
    return { ...initial, ...Object.fromEntries(slices) };
  } catch {
    return initial;
  }
}

function snapshot(state: RootState): LastVisit | null {
  const { selectedBudget, selectedMonth, isRestored } = state.budgets;
  // Until the server has confirmed the budget, the saved copy is the better one.
  if (!state.auth.sessionId || !selectedBudget?.id || isRestored || !ownsSession(state.auth)) return null;
  const month = getCurrentMonthKey();
  const { accounts, categories, payees, tags, loans, transactions, dashboard, reports } = state;
  const firstPage = transactions.query === `limit=${TRANSACTIONS_PAGE_SIZE}` && transactions.loading === LoadingState.SUCCESS;
  const { filters, preset, cashFlow } = reports;
  // Filters and range start over with each visit, so only that report is of use.
  const openingReport = preset === '12m' && !hasActiveReportFilters(filters);
  return {
    build: BUILD,
    sessionId: state.auth.sessionId,
    budgetId: selectedBudget.id,
    month,
    state: {
      accounts: {
        allAccounts: accounts.allAccounts,
        budgetAccounts: accounts.budgetAccounts,
        trackingAccounts: accounts.trackingAccounts,
        loanAccounts: accounts.loanAccounts,
      },
      payees: { allPayees: payees.allPayees, statsById: payees.statsById, rules: payees.rules },
      tags: { allTags: tags.allTags },
      loans: { loanMetadata: loans.loanMetadata },
      ...(selectedMonth === month && categories.groupsMonth === month && {
        categories: {
          allCategories: categories.allCategories,
          allCategoryGroups: categories.allCategoryGroups,
          groupsMonth: categories.groupsMonth,
          inflowAmount: categories.inflowAmount,
          inflowLoaded: categories.inflowLoaded,
        },
      }),
      ...(firstPage && {
        transactions: {
          transactions: transactions.transactions.slice(0, TRANSACTIONS_PAGE_SIZE),
          total: transactions.total,
          pendingApprovalCount: transactions.pendingApprovalCount,
          query: transactions.query,
        },
      }),
      ...(dashboard.cashFlow?.endMonth === month && {
        dashboard: {
          activity: dashboard.activity,
          activityTruncated: dashboard.activityTruncated,
          activityStart: dashboard.activityStart,
          cashFlow: dashboard.cashFlow,
          cashFlowMonth: dashboard.cashFlowMonth,
        },
      }),
      ...(openingReport && cashFlow?.endMonth === month && { reports: { cashFlow } }),
    },
  };
}

const SAVED_SLICES = ['accounts', 'categories', 'payees', 'tags', 'loans', 'transactions', 'dashboard', 'reports', 'budgets'] as const;
/** Long enough for a burst of loads or edits to end. */
const SAVE_DELAY_MS = 1500;

/** Saves the visit a moment after its data changes, and when the page is left. */
export function keepLastVisit(getState: () => RootState, subscribe: (listener: () => void) => void) {
  let saved = getState();
  let timer: number | undefined;

  const save = () => {
    window.clearTimeout(timer);
    timer = undefined;
    const state = getState();
    saved = state;
    const visit = snapshot(state);
    if (!visit) return;
    try {
      // A page that never loaded a slice must not drop what another visit saved.
      const before = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? 'null') as LastVisit | null;
      if (before?.sessionId === visit.sessionId && before.build === visit.build && before.budgetId === visit.budgetId && before.month === visit.month) {
        visit.state = { ...before.state, ...visit.state };
      }
      localStorage.setItem(STORAGE_KEY, JSON.stringify(visit));
    } catch {
      // Full or blocked storage: the next visit just starts without it.
      clearLastVisit();
    }
  };

  subscribe(() => {
    const state = getState();
    if (!state.auth.tokens) {
      saved = state;
      window.clearTimeout(timer);
      timer = undefined;
      return;
    }
    if (timer === undefined && SAVED_SLICES.some((slice) => state[slice] !== saved[slice])) {
      timer = window.setTimeout(save, SAVE_DELAY_MS);
    }
  });
  window.addEventListener('pagehide', () => {
    if (timer !== undefined) save();
  });
}

export function clearLastVisit() {
  try {
    localStorage.removeItem(STORAGE_KEY);
    clearOpeningAccount();
  } catch {
    // nothing to clear
  }
}
