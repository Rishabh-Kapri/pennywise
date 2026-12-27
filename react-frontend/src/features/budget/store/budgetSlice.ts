import {
  createAsyncThunk,
  createSelector,
  createSlice,
  type PayloadAction,
} from '@reduxjs/toolkit';
import type { Budget, BudgetState } from '../types/budget.types';
import type { BudgetOnboarding } from '@/features/onboarding/types';
import { LoadingState, apiClient, getCurrentMonthKey } from '@/utils';
import type { RootState } from '@/app/store';
import { getSelectedMonthInHumanFormat } from '@/utils/date.utils';

export interface BudgetTemplateGroupInput {
  name: string;
  categories: { name: string }[];
}

export interface CreateBudgetPayload {
  name: string;
  templateGroups: BudgetTemplateGroupInput[];
}

export interface UpdateBudgetSelectionPayload {
  budget: Budget;
  isSelected: boolean;
}

const BUDGETS_STORAGE_KEY = 'pennywise_budgets';

/**
 * The budget list from the last visit, so a reload can draw the app and start
 * loading its data without waiting for `GET /budgets`. Null when there is
 * none, or when the open budget is still being set up (its wizard needs the
 * server's state).
 */
export function loadSavedBudgets(sessionId: string): BudgetState | null {
  try {
    const saved = JSON.parse(localStorage.getItem(BUDGETS_STORAGE_KEY) ?? 'null');
    if (saved?.sessionId !== sessionId || !Array.isArray(saved.budgets)) return null;
    const budgets: Budget[] = saved.budgets;
    const selectedBudget = budgets.find((budget) => budget.isSelected);
    if (!selectedBudget?.id || (selectedBudget.onboarding && selectedBudget.onboarding.step !== 'done')) return null;
    return { ...initialState, allBudgets: budgets, selectedBudget, selectedMonth: getCurrentMonthKey(), isRestored: true };
  } catch {
    return null;
  }
}

/** Keeps localStorage in step with the budget list; cleared with the session. */
export function saveBudgets({ allBudgets, selectedBudget }: BudgetState, sessionId: string | null) {
  try {
    if (!sessionId || !selectedBudget) {
      localStorage.removeItem(BUDGETS_STORAGE_KEY);
      return;
    }
    const budgets = allBudgets.map((budget) => ({ ...budget, isSelected: budget.id === selectedBudget.id }));
    localStorage.setItem(BUDGETS_STORAGE_KEY, JSON.stringify({ sessionId, budgets }));
  } catch (e) {
    console.error('Error saving budgets to storage:', e);
  }
}

const initialState: BudgetState = {
  visit: 0,
  allBudgets: [],
  selectedBudget: null,
  selectedMonth: '',
  isRestored: false,
  loading: LoadingState.IDLE,
  error: null,
};

export const fetchAllBudgets = createAsyncThunk<Budget[]>(
  'budgets/fetchAllBudgets',
  async () => {
    return await apiClient.get<Budget[]>('budgets');
  },
);

export const createBudget = createAsyncThunk<Budget, CreateBudgetPayload>(
  'budgets/createBudget',
  async (budget) => {
    return await apiClient.post<Budget>(
      'budgets',
      budget,
    );
  },
);

export const updateBudgetSelection = createAsyncThunk<
  void,
  UpdateBudgetSelectionPayload
>('budgets/updateBudgetSelection', async ({ budget, isSelected }) => {
  // Selection is per member, and selecting one budget unselects the others,
  // so only a select is sent. Sending the name too would read as a rename,
  // which only the owner may do.
  if (!budget.id || !isSelected) {
    return;
  }

  await apiClient.patch<Budget, { isSelected: boolean }>(`budgets/${budget.id}`, { isSelected });
});

/** Reloads the budget list and opens budgetId, e.g. one just joined. */
export const openBudget = createAsyncThunk<void, string, { state: RootState }>(
  'budgets/openBudget',
  async (budgetId, { dispatch, getState }) => {
    await dispatch(fetchAllBudgets()).unwrap();
    const budget = getState().budgets.allBudgets.find((b) => b.id === budgetId);
    if (!budget) return;
    dispatch(setSelectedBudget(budget));
    await dispatch(updateBudgetSelection({ budget, isSelected: true }));
  },
);

const budgetSlice = createSlice({
  name: 'budgets',
  initialState,
  reducers: {
    setSelectedMonth: (state, action: PayloadAction<string>) => {
      state.selectedMonth = action.payload;
    },
    /** Stores the onboarding state the API returned for the selected budget. */
    budgetOnboardingUpdated: (state, action: PayloadAction<BudgetOnboarding>) => {
      if (!state.selectedBudget) return;
      state.selectedBudget.onboarding = action.payload;
      const budget = state.allBudgets.find((b) => b.id === state.selectedBudget?.id);
      if (budget) budget.onboarding = action.payload;
    },
    setSelectedBudget: (state, action: PayloadAction<Budget>) => {
      state.selectedBudget = { ...action.payload, isSelected: true };
      state.listRequestId = undefined;
      state.loading = LoadingState.SUCCESS;
      state.error = null;
      state.isRestored = false;
      state.allBudgets = state.allBudgets.map((budget) => ({
        ...budget,
        isSelected: budget.id === action.payload.id,
      }));
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchAllBudgets.pending, (state, action) => {
        state.listRequestId = action.meta.requestId;
        state.loading = LoadingState.PENDING;
        state.error = null;
      })
      .addCase(fetchAllBudgets.fulfilled, (state, action) => {
        if (state.listRequestId !== action.meta.requestId) return;
        state.listRequestId = undefined;
        state.loading = LoadingState.SUCCESS;
        const budgets = action.payload ?? [];
        state.allBudgets = budgets;
        const selectedId = state.selectedBudget?.id;
        state.selectedBudget = budgets.find((budget) => budget.isSelected)
          ?? budgets.find((budget) => budget.id === selectedId)
          ?? budgets[0] ?? null;
        if (!state.selectedMonth) state.selectedMonth = getCurrentMonthKey();
        state.isRestored = false;
        state.error = null;
      })
      .addCase(fetchAllBudgets.rejected, (state, action) => {
        if (state.listRequestId !== action.meta.requestId) return;
        state.listRequestId = undefined;
        state.loading = LoadingState.ERROR;
        state.error = action.error.message ?? 'Failed to load budgets';
      })
      .addCase(createBudget.pending, (state) => {
        state.loading = LoadingState.PENDING;
        state.error = null;
      })
      .addCase(createBudget.fulfilled, (state, action) => {
        state.loading = LoadingState.SUCCESS;
        state.isRestored = false;
        state.listRequestId = undefined;
        state.selectedBudget = { ...action.payload, isSelected: true };
        state.allBudgets = [
          state.selectedBudget,
          ...state.allBudgets.filter((budget) => budget.id !== action.payload.id).map((budget) => ({ ...budget, isSelected: false })),
        ];
        state.selectedMonth = getCurrentMonthKey();
        state.error = null;
      })
      .addCase(createBudget.rejected, (state, action) => {
        state.loading = LoadingState.ERROR;
        state.error = action.error.message ?? 'Failed to create budget';
      });
  },
});

export const { setSelectedMonth, setSelectedBudget, budgetOnboardingUpdated } = budgetSlice.actions;

export default budgetSlice.reducer;

// Selectors
export const selectSelectedMonth = (state: RootState) => state.budgets.selectedMonth;
export const selectSelectedBudget = (state: RootState) => state.budgets.selectedBudget;
export const selectAllBudgets = (state: RootState) => state.budgets.allBudgets;
export const selectBudgetLoading = (state: RootState) => state.budgets.loading;
export const selectBudgetError = (state: RootState) => state.budgets.error;

export const selectMonthInHumanFormat = createSelector(
  [selectSelectedMonth],
  (month) => getSelectedMonthInHumanFormat(month),
);
