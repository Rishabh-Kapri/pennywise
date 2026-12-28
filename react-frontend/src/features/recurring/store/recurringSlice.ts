import { createAsyncThunk, createSlice, isPending, isRejected } from '@reduxjs/toolkit';
import { apiClient, LoadingState } from '@/utils';
import { addLoadingCases } from '@/utils/loadingCases';
import type { RootState } from '@/app/store';
import type {
  RecurringRunResult,
  RecurringState,
  RecurringTransaction,
  RecurringTransactionDraft,
} from '../types/recurring.types';

const ENDPOINT = 'recurring-transactions';

export const fetchRecurringTransactions = createAsyncThunk<RecurringTransaction[]>(
  'recurring/fetchAll',
  async () => (await apiClient.get<RecurringTransaction[] | null>(ENDPOINT)) ?? [],
);

export const createRecurringTransaction = createAsyncThunk<RecurringTransaction, RecurringTransactionDraft>(
  'recurring/create',
  (draft) => apiClient.post<RecurringTransaction>(ENDPOINT, draft),
);

export const updateRecurringTransaction = createAsyncThunk<
  RecurringTransaction,
  { id: string; draft: RecurringTransactionDraft }
>('recurring/update', ({ id, draft }) => apiClient.patch<RecurringTransaction>(`${ENDPOINT}/${id}`, draft));

export const deleteRecurringTransaction = createAsyncThunk<string, string>('recurring/delete', async (id) => {
  await apiClient.delete(`${ENDPOINT}/${id}`);
  return id;
});

export const runRecurringTransactions = createAsyncThunk<RecurringRunResult, void>(
  'recurring/run',
  async (_, { dispatch }) => {
    const result = await apiClient.post<RecurringRunResult>(`${ENDPOINT}/run`, {});
    // rules advance their nextDate when they fire, so pull the fresh list
    await dispatch(fetchRecurringTransactions());
    return result;
  },
);

const initialState: RecurringState = {
  rules: [],
  loading: LoadingState.IDLE,
  saving: false,
  lastRun: null,
  error: null,
};

const recurringSlice = createSlice({
  name: 'recurring',
  initialState,
  reducers: {},
  extraReducers: (builder) => {
    addLoadingCases(builder, fetchRecurringTransactions, 'Failed to load recurring transactions', (state, action) => {
      state.rules = action.payload;
    });
    builder
      .addCase(createRecurringTransaction.fulfilled, (state, action) => {
        state.saving = false;
        state.rules.push(action.payload);
      })
      .addCase(updateRecurringTransaction.fulfilled, (state, action) => {
        state.saving = false;
        state.rules = state.rules.map((rule) => (rule.id === action.payload.id ? action.payload : rule));
      })
      .addCase(deleteRecurringTransaction.fulfilled, (state, action) => {
        state.rules = state.rules.filter((rule) => rule.id !== action.payload);
      })
      .addCase(runRecurringTransactions.fulfilled, (state, action) => {
        state.lastRun = action.payload;
      })
      .addMatcher(isPending(createRecurringTransaction, updateRecurringTransaction), (state) => {
        state.saving = true;
        state.error = null;
      })
      .addMatcher(isRejected(createRecurringTransaction, updateRecurringTransaction), (state) => {
        state.saving = false;
      });
    const failures = [
      [createRecurringTransaction, 'create recurring transaction'],
      [updateRecurringTransaction, 'update recurring transaction'],
      [deleteRecurringTransaction, 'delete recurring transaction'],
      [runRecurringTransactions, 'run recurring transactions'],
    ] as const;
    for (const [thunk, what] of failures) {
      builder.addMatcher(thunk.rejected.match, (state, action) => {
        state.error = action.error.message ?? `Failed to ${what}`;
      });
    }
  },
});

export default recurringSlice.reducer;

// Selectors
export const selectRecurringRules = (state: RootState) => state.recurring.rules;
export const selectRecurringLoading = (state: RootState) => state.recurring.loading;
export const selectRecurringSaving = (state: RootState) => state.recurring.saving;
export const selectRecurringError = (state: RootState) => state.recurring.error;
export const selectRecurringLastRun = (state: RootState) => state.recurring.lastRun;
