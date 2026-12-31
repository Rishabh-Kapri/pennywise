import { createAsyncThunk, createSelector, createSlice, isAnyOf } from '@reduxjs/toolkit';
import type { RootState } from '../../../app/store';
import { apiClient } from '../../../utils/api';
import type { LoadingState, PaginationResponse } from '../../../utils/constants';
import { addDays, shiftMonth, todayKey } from '../../../utils/date';
import { BudgetAccountType, TrackingAccountType, type Account } from '../../accounts/types';
import { setSelectedBudget } from '../../budget/store/budgetSlice';
import { summarizeCashFlow } from '../../reports/cashFlow';
import type { CashFlowReport } from '../../reports/types';
import {
  createTransaction,
  deleteTransactionById,
  fetchAllTransactions,
  updateTransaction,
  updateTransactionStatus
} from '../../transactions/store/transactionSlice';
import type { Transaction } from '../../transactions/types';

// Keep a separate window for balance history. The shared list may be filtered.

/** Days of history behind the balance chart's longest range. */
export const ACTIVITY_DAYS = 183;
const ACTIVITY_LIMIT = 1000;
/** Months before the selected one that feed the cash-flow averages. */
const AVERAGE_MONTHS = 6;

interface DashboardState {
  activity: Transaction[];
  activityTruncated: boolean;
  activityStart: string;
  activityLoading: LoadingState;
  activityRequestId: string | null;
  cashFlow: CashFlowReport | null;
  cashFlowRequestId: string | null;
  cashFlowLoading: LoadingState;
  /** bumped whenever transactions change elsewhere, so the dashboard refetches */
  revision: number;
  /** the shared list was asked to load after the activity here was, so it may know of changes this doesn't */
  listIsNewer: boolean;
  activityError: string | null;
  cashFlowError: string | null;
}

const initialState: DashboardState = {
  activity: [],
  activityTruncated: false,
  activityStart: '',
  activityLoading: 'idle',
  activityRequestId: null,
  cashFlow: null,
  cashFlowRequestId: null,
  cashFlowLoading: 'idle',
  revision: 0,
  listIsNewer: false,
  activityError: null,
  cashFlowError: null
};

export const fetchDashboardActivity = createAsyncThunk('dashboard/fetchActivity', async () => {
  const startDate = addDays(todayKey(), -ACTIVITY_DAYS);
  const res = await apiClient.get<PaginationResponse<Transaction[]>>(
    `transactions/normalized?startDate=${startDate}&limit=${ACTIVITY_LIMIT}`
  );
  return { startDate, transactions: res.data ?? [], truncated: Boolean(res.pagination?.nextCursor) };
});

export const fetchDashboardCashFlow = createAsyncThunk('dashboard/fetchCashFlow', async (month: string) =>
  apiClient.get<CashFlowReport>(
    `reports/cashflow?startMonth=${shiftMonth(month, -AVERAGE_MONTHS)}&endMonth=${month}`
  )
);

const transactionsChanged = isAnyOf(
  createTransaction.fulfilled,
  updateTransaction.fulfilled,
  updateTransactionStatus.fulfilled,
  deleteTransactionById.fulfilled
);

const dashboardSlice = createSlice({
  name: 'dashboard',
  initialState,
  reducers: {},
  extraReducers: (builder) => {
    builder
      .addCase(fetchDashboardActivity.pending, (state, action) => {
        state.activityLoading = 'pending';
        state.activityRequestId = action.meta.requestId;
        state.listIsNewer = false;
      })
      .addCase(fetchDashboardActivity.fulfilled, (state, action) => {
        if (state.activityRequestId !== action.meta.requestId) return;
        state.activity = action.payload.transactions;
        state.activityTruncated = action.payload.truncated;
        state.activityStart = action.payload.startDate;
        state.activityLoading = 'success';
        state.activityError = null;
      })
      .addCase(fetchDashboardActivity.rejected, (state, action) => {
        if (state.activityRequestId !== action.meta.requestId) return;
        state.activityLoading = 'error';
        state.activityError = action.error.message ?? 'Failed to load recent activity';
      })
      .addCase(fetchDashboardCashFlow.pending, (state, action) => {
        state.cashFlowLoading = 'pending';
        state.cashFlowRequestId = action.meta.requestId;
      })
      .addCase(fetchDashboardCashFlow.fulfilled, (state, action) => {
        if (state.cashFlowRequestId !== action.meta.requestId) return;
        state.cashFlow = action.payload;
        state.cashFlowLoading = 'success';
        state.cashFlowError = null;
      })
      .addCase(fetchDashboardCashFlow.rejected, (state, action) => {
        if (state.cashFlowRequestId !== action.meta.requestId) return;
        state.cashFlowLoading = 'error';
        state.cashFlowError = action.error.message ?? 'Failed to load cash flow';
      })
      // another budget's numbers must not linger while the new ones load
      .addCase(setSelectedBudget, () => initialState)
      // Websocket pushes refetch the shared list's first page and edits
      // anywhere change it; either way, refresh. At app start both load
      // together, and what the dashboard asked for is already current.
      .addCase(fetchAllTransactions.pending, (state, action) => {
        if (!action.meta.arg?.cursor) state.listIsNewer = true;
      })
      .addCase(fetchAllTransactions.fulfilled, (state, action) => {
        if (!action.meta.arg?.cursor && state.listIsNewer) state.revision += 1;
      })
      .addMatcher(transactionsChanged, (state) => {
        state.revision += 1;
      });
  }
});

export default dashboardSlice.reducer;

const ACCOUNT_ORDER: Record<string, number> = {
  [BudgetAccountType.CHECKING]: 0,
  [BudgetAccountType.SAVINGS]: 1,
  [TrackingAccountType.ASSET]: 2,
  [BudgetAccountType.CREDIT_CARD]: 3
};

/** Open budget accounts plus tracked assets: the money that's "yours" day to day. */
export const selectDashboardAccounts = createSelector(
  [(state: RootState) => state.accounts.budgetAccounts, (state: RootState) => state.accounts.trackingAccounts],
  (budgetAccounts, trackingAccounts): Account[] =>
    [...budgetAccounts, ...trackingAccounts.filter((account) => account.type === TrackingAccountType.ASSET)]
      .filter((account) => !account.closed && !account.deleted && account.id)
      .sort((a, b) => (ACCOUNT_ORDER[a.type] ?? 9) - (ACCOUNT_ORDER[b.type] ?? 9) || a.name.localeCompare(b.name))
);

export const selectActivityWindow = createSelector(
  [
    (state: RootState) => state.dashboard.activity,
    (state: RootState) => state.dashboard.activityTruncated,
    (state: RootState) => state.dashboard.activityStart
  ],
  (activity, truncated, start) => ({
    start,
    // truncated: only the span the loaded rows cover is complete
    reliableStart: truncated && activity.length > 0 ? activity[activity.length - 1].date : start
  })
);

export interface MonthCashFlow {
  month: string;
  income: number;
  spending: number;
  net: number;
  prevIncome: number | null;
  prevSpending: number | null;
  avgIncome: number;
  avgSpending: number;
  avgMonths: number;
}

const selectFlow = createSelector(
  [(state: RootState) => state.dashboard.cashFlow, (state: RootState) => state.reports.groupTreatments,
    (state: RootState) => state.budgets.selectedMonth],
  (report, treatments, month) => {
    if (report?.endMonth !== month) return null;
    const summary = summarizeCashFlow(report, treatments);
    const spending = (m: string) => (summary.spendingMonthly[m] ?? 0) + (summary.oneOffMonthly[m] ?? 0);
    return { month, months: report.months, summary, spending };
  }
);

export const selectMonthCashFlow = createSelector(
  [selectFlow],
  (flow): MonthCashFlow | null => {
    if (!flow) return null;
    const { month, months, summary, spending } = flow;
    const income = (m: string) => summary.incomeMonthly[m] ?? 0;
    const active = (m: string) => income(m) !== 0 || spending(m) !== 0;
    const prevMonth = shiftMonth(month, -1);
    const earlier = months.filter((m) => m < month && active(m));
    const average = (pick: (m: string) => number) =>
      earlier.length ? earlier.reduce((sum, m) => sum + pick(m), 0) / earlier.length : 0;
    return {
      month,
      income: income(month),
      spending: spending(month),
      net: income(month) - spending(month),
      prevIncome: active(prevMonth) ? income(prevMonth) : null,
      prevSpending: active(prevMonth) ? spending(prevMonth) : null,
      avgIncome: average(income),
      avgSpending: average(spending),
      avgMonths: earlier.length
    };
  }
);

export interface SpendingGroup {
  id: string;
  name: string;
  spent: number;
  categories: { id: string; name: string; spent: number; available: number }[];
}

export const selectSpendingSummary = createSelector(
  [selectFlow, (state: RootState) => state.categories.allCategoryGroups, (state: RootState) => state.categories.groupsMonth],
  (flow, categoryGroups, groupsMonth) => {
    if (!flow || flow.month !== groupsMonth) return null;
    const { month, summary } = flow;
    const balances = new Map(categoryGroups.flatMap((group) => group.categories ?? [])
      .map((category) => [category.id, category.balance?.[month] ?? 0]));
    const groups: SpendingGroup[] = summary.groups
      .filter((group) => group.treatment !== 'saving')
      .map(({ id, name, monthly, categories }) => ({
        id, name, spent: monthly[month] ?? 0,
        categories: categories
          .filter((category) => balances.has(category.id) && (category.monthly[month] ?? 0) > 0)
          .map((category) => ({
            id: category.id,
            name: category.name,
            spent: category.monthly[month],
            available: balances.get(category.id)!
          }))
          .sort((a, b) => b.spent - a.spent)
      }))
      .filter((group) => group.categories.length > 0)
      .sort((a, b) => b.spent - a.spent);
    return { month, groups };
  }
);

/** End-of-day balance of the given accounts, walked back from their current balance. */
export function buildBalanceHistory(
  currentBalance: number,
  transactions: Transaction[],
  accountIds: Set<string>,
  start: string,
  today: string
): { date: string; balance: number; change: number }[] {
  const netByDate = new Map<string, number>();
  for (const txn of transactions) {
    if (txn.status === 'REJECTED' || !accountIds.has(txn.accountId)) continue;
    netByDate.set(txn.date, (netByDate.get(txn.date) ?? 0) + (txn.inflow ?? 0) - (txn.outflow ?? 0));
  }
  // account balances already include anything dated after today
  let balance = currentBalance;
  for (const [date, net] of netByDate) if (date > today) balance -= net;

  const points: { date: string; balance: number; change: number }[] = [];
  for (let date = today; date >= start; date = addDays(date, -1)) {
    const change = netByDate.get(date) ?? 0;
    points.push({ date, balance, change });
    balance -= change;
  }
  points.reverse();
  // before the accounts' first transaction the walk sits at zero
  const firstActive = points.findIndex((point) => point.change !== 0);
  if (firstActive > 0 && points.slice(0, firstActive).every((point) => Math.abs(point.balance) < 0.5)) {
    return points.slice(firstActive);
  }
  return points;
}

export const selectNeedsReviewCount = createSelector(
  [(state: RootState) => state.dashboard.activity],
  (activity) => activity.filter((txn) => txn.status === 'UNAPPROVED').length
);

export interface MonthSpending {
  month: string;
  spending: number;
}

/** Spending for the last six months of the report, ending at its end month. */
export const selectMonthlySpending = createSelector(
  [selectFlow],
  (flow): MonthSpending[] => flow?.months.slice(-6).map((month) => ({ month, spending: flow.spending(month) })) ?? []
);
