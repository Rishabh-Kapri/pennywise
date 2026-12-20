import { createAsyncThunk, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import {
  EMPTY_REPORT_FILTERS,
  type CashFlowReport,
  type GroupTreatment,
  type NetWorthReport,
  type ReportFilters,
  type ReportPreset,
  type ReportRange,
  type ReportState,
} from '../types/report.types';
import { apiClient, LoadingState } from '@/utils';
import { getCurrentMonthKey } from '@/utils/date.utils';
import { cashFlowReportEndpoint, reportStartMonth } from '@/app/startupRequests';
import { setSelectedBudget } from '@/features/budget/store/budgetSlice';
import type { RootState } from '@/app/store';

export interface ReportQueryArgs {
  range: ReportRange;
  filters: ReportFilters;
}

/** The filters, as they follow a report's months. */
function filterQuery({ filters }: ReportQueryArgs): string {
  const params = new URLSearchParams();
  if (filters.person) params.set('person', filters.person);
  if (filters.accountIds.length > 0) {
    params.set('accountIds', filters.accountIds.join(','));
  }
  if (filters.categoryIds.length > 0) {
    params.set('categoryIds', filters.categoryIds.join(','));
  }
  if (filters.tagIds.length > 0) {
    params.set('tagIds', filters.tagIds.join(','));
  }
  const query = params.toString();
  return query && `&${query}`;
}

export const fetchCashFlowReport = createAsyncThunk<CashFlowReport, ReportQueryArgs>(
  'reports/fetchCashFlow',
  async (args) => {
    return await apiClient.get<CashFlowReport>(
      cashFlowReportEndpoint(args.range.startMonth, args.range.endMonth) + filterQuery(args),
    );
  },
);

export const fetchNetWorthReport = createAsyncThunk<NetWorthReport, ReportQueryArgs>(
  'reports/fetchNetWorth',
  async (args) => {
    return await apiClient.get<NetWorthReport>(
      `reports/networth?startMonth=${args.range.startMonth}&endMonth=${args.range.endMonth}${filterQuery(args)}`,
    );
  },
);

// Group treatments are a per-device preference; group ids are globally
// unique, so one map serves every budget.
const TREATMENTS_KEY = 'pennywise.reports.groupTreatments';

/** Keeps localStorage in step with the treatments; the store calls it on every change. */
export function saveTreatments(treatments: Record<string, GroupTreatment>) {
  try {
    localStorage.setItem(TREATMENTS_KEY, JSON.stringify(treatments));
  } catch {
    // storage can be full or disabled; the choice then lasts this session
  }
}

function loadTreatments(): Record<string, GroupTreatment> {
  try {
    return JSON.parse(localStorage.getItem(TREATMENTS_KEY) ?? '{}') as Record<string, GroupTreatment>;
  } catch {
    return {};
  }
}

const initialState: ReportState = {
  range: {
    startMonth: reportStartMonth(getCurrentMonthKey()),
    endMonth: getCurrentMonthKey(),
  },
  preset: '12m',
  filters: EMPTY_REPORT_FILTERS,
  cashFlow: null,
  cashFlowLoading: LoadingState.IDLE,
  groupTreatments: loadTreatments(),
  netWorth: null,
  netWorthLoading: LoadingState.IDLE,
  error: null,
};

const reportSlice = createSlice({
  name: 'reports',
  initialState,
  reducers: {
    // changing the range or filters invalidates all cached reports so the
    // active tab refetches
    setRange: (state, action: PayloadAction<{ range: ReportRange; preset: ReportPreset }>) => {
      state.range = action.payload.range;
      state.preset = action.payload.preset;
      invalidateReports(state);
    },
    invalidate: invalidateReports,
    setReportFilters: (state, action: PayloadAction<ReportFilters>) => {
      state.filters = action.payload;
      invalidateReports(state);
    },
    setGroupTreatment: (state, action: PayloadAction<{ groupId: string; treatment: GroupTreatment | null }>) => {
      const { groupId, treatment } = action.payload;
      if (treatment === null) {
        delete state.groupTreatments[groupId];
      } else {
        state.groupTreatments[groupId] = treatment;
      }
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(setSelectedBudget, (state) => {
        // filters hold the old budget's account/category ids
        state.filters = EMPTY_REPORT_FILTERS;
        invalidateReports(state);
      })
      .addCase(fetchCashFlowReport.pending, (state, action) => {
        state.cashFlowRequest = action.meta.requestId;
        state.cashFlowLoading = LoadingState.PENDING;
        state.error = null;
      })
      .addCase(fetchCashFlowReport.fulfilled, (state, action) => {
        if (state.cashFlowRequest !== action.meta.requestId) return;
        state.cashFlowLoading = LoadingState.SUCCESS;
        state.cashFlow = action.payload;
      })
      .addCase(fetchCashFlowReport.rejected, (state, action) => {
        if (state.cashFlowRequest !== action.meta.requestId) return;
        state.cashFlowLoading = LoadingState.ERROR;
        state.error = action.error.message ?? null;
      })
      .addCase(fetchNetWorthReport.pending, (state, action) => {
        state.netWorthRequest = action.meta.requestId;
        state.netWorthLoading = LoadingState.PENDING;
        state.error = null;
      })
      .addCase(fetchNetWorthReport.fulfilled, (state, action) => {
        if (state.netWorthRequest !== action.meta.requestId) return;
        state.netWorthLoading = LoadingState.SUCCESS;
        state.netWorth = action.payload;
      })
      .addCase(fetchNetWorthReport.rejected, (state, action) => {
        if (state.netWorthRequest !== action.meta.requestId) return;
        state.netWorthLoading = LoadingState.ERROR;
        state.error = action.error.message ?? null;
      });
  },
});

function invalidateReports(state: ReportState) {
  state.cashFlowRequest = undefined;
  state.netWorthRequest = undefined;
  state.cashFlow = null;
  state.cashFlowLoading = LoadingState.IDLE;
  state.netWorth = null;
  state.netWorthLoading = LoadingState.IDLE;
  state.error = null;
}

export const { invalidate: refreshReports, setRange, setReportFilters, setGroupTreatment } = reportSlice.actions;

export default reportSlice.reducer;

// Selectors
export const selectReportRange = (state: RootState) => state.reports.range;
export const selectReportFilters = (state: RootState) => state.reports.filters;
export const selectReportPreset = (state: RootState) => state.reports.preset;
export const selectCashFlowReport = (state: RootState) => state.reports.cashFlow;
export const selectCashFlowLoading = (state: RootState) => state.reports.cashFlowLoading;
export const selectGroupTreatments = (state: RootState) => state.reports.groupTreatments;
export const selectNetWorthReport = (state: RootState) => state.reports.netWorth;
export const selectNetWorthLoading = (state: RootState) => state.reports.netWorthLoading;
export const selectReportError = (state: RootState) => state.reports.error;
