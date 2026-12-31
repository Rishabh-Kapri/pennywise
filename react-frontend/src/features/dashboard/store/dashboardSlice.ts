import { createAsyncThunk, createSlice, isAnyOf } from '@reduxjs/toolkit';
import { activityEndpoint, cashFlowEndpoint } from '@/app/startupRequests';
import type { CashFlowReport } from '@/features/reports/types/report.types';
import {
  createTransaction,
  deleteTransactionById,
  updateTransaction,
  updateTransactionStatus,
} from '@/features/transactions/store/transactionSlice';
import type { Transaction } from '@/features/transactions/types/transaction.types';
import { apiClient, LoadingState } from '@/utils';
import type { PaginationResponse } from '@/utils/common.constants';

interface DashboardState {
  activity: { month: string; rows: Transaction[] } | null;
  activityRequestId?: string;
  activityLoading: LoadingState;
  cashFlow: CashFlowReport | null;
  cashFlowRequestId?: string;
  cashFlowLoading: LoadingState;
  revision: number;
}

const initialState: DashboardState = {
  activity: null,
  activityLoading: LoadingState.IDLE,
  cashFlow: null,
  cashFlowLoading: LoadingState.IDLE,
  revision: 0,
};

export const fetchDashboardActivity = createAsyncThunk('dashboard/fetchActivity', async (month: string) => {
  const res = await apiClient.get<PaginationResponse<Transaction[]>>(activityEndpoint(month));
  return { month, rows: res.data ?? [] };
});

export const fetchDashboardCashFlow = createAsyncThunk('dashboard/fetchCashFlow', (month: string) =>
  apiClient.get<CashFlowReport>(cashFlowEndpoint(month)),
);

const transactionsChanged = isAnyOf(
  createTransaction.fulfilled,
  updateTransaction.fulfilled,
  updateTransactionStatus.fulfilled,
  deleteTransactionById.fulfilled,
);

const dashboardSlice = createSlice({
  name: 'dashboard',
  initialState,
  reducers: {
    dashboardOutdated: (state) => {
      state.revision += 1;
    },
  },
  extraReducers: (builder) => {
    // Each card can fail or finish independently. A month can be revisited
    // before its first request finishes, so matching the month isn't enough.
    builder
      .addCase(fetchDashboardActivity.pending, (state, action) => {
        state.activityLoading = LoadingState.PENDING;
        state.activityRequestId = action.meta.requestId;
      })
      .addCase(fetchDashboardActivity.fulfilled, (state, action) => {
        if (state.activityRequestId !== action.meta.requestId) return;
        state.activity = action.payload;
        state.activityLoading = LoadingState.SUCCESS;
      })
      .addCase(fetchDashboardActivity.rejected, (state, action) => {
        if (state.activityRequestId === action.meta.requestId) state.activityLoading = LoadingState.ERROR;
      })
      .addCase(fetchDashboardCashFlow.pending, (state, action) => {
        state.cashFlowLoading = LoadingState.PENDING;
        state.cashFlowRequestId = action.meta.requestId;
      })
      .addCase(fetchDashboardCashFlow.fulfilled, (state, action) => {
        if (state.cashFlowRequestId !== action.meta.requestId) return;
        state.cashFlow = action.payload;
        state.cashFlowLoading = LoadingState.SUCCESS;
      })
      .addCase(fetchDashboardCashFlow.rejected, (state, action) => {
        if (state.cashFlowRequestId === action.meta.requestId) state.cashFlowLoading = LoadingState.ERROR;
      })
      .addMatcher(transactionsChanged, (state) => {
        state.revision += 1;
      });
  },
});

export const { dashboardOutdated } = dashboardSlice.actions;
export default dashboardSlice.reducer;
