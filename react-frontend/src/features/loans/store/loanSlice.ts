import { createAsyncThunk, createSlice, isFulfilled, isRejected } from '@reduxjs/toolkit';
import type { LoanMetadata, LoanState } from '../types/loan.types';
import { apiClient, LoadingState } from '@/utils';
import { addLoadingCases } from '@/utils/loadingCases';
import type { RootState } from '@/app/store';

export const fetchAllLoanMetadata = createAsyncThunk<LoanMetadata[]>(
  'loans/fetchAllLoanMetadata',
  async () => (await apiClient.get<LoanMetadata[] | null>('loan-metadata')) ?? [],
);

export const createLoanMetadata = createAsyncThunk<LoanMetadata, LoanMetadata>('loans/createLoanMetadata', (loan) =>
  apiClient.post<LoanMetadata>('loan-metadata', loan),
);

export const updateLoanMetadata = createAsyncThunk<LoanMetadata, { accountId: string; updates: Partial<LoanMetadata> }>(
  'loans/updateLoanMetadata',
  ({ accountId, updates }) => apiClient.patch<LoanMetadata>(`loan-metadata/${accountId}`, updates),
);

const initialState: LoanState = {
  loanMetadata: {},
  loading: LoadingState.IDLE,
  error: null,
};

const loanSlice = createSlice({
  name: 'loans',
  initialState,
  reducers: {},
  extraReducers: (builder) => {
    addLoadingCases(builder, fetchAllLoanMetadata, null, (state, action) => {
      state.loanMetadata = Object.fromEntries(action.payload.map((loan) => [loan.accountId, loan]));
      state.error = null;
    });
    builder
      .addMatcher(isFulfilled(createLoanMetadata, updateLoanMetadata), (state, action) => {
        state.loanMetadata[action.payload.accountId] = action.payload;
      })
      .addMatcher(isRejected(createLoanMetadata, updateLoanMetadata), (state, action) => {
        state.error = action.error.message ?? null;
      });
  },
});

export default loanSlice.reducer;

// Selectors
export const selectAllLoanMetadata = (state: RootState) => state.loans.loanMetadata;
