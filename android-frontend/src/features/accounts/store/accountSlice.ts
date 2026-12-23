import { createAsyncThunk, createSelector, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import { apiClient } from '../../../utils/api';
import { LoadingState } from '../../../utils/constants';
import type { RootState } from '../../../app/store';
import {
  BudgetAccountType,
  LoanAccountType,
  TrackingAccountType,
  type Account,
  type AccountEdits,
  type AccountState,
  type NewAccount
} from '../types';
import { fetchAllPayees } from '../../payees/store/payeeSlice';

const initialState: AccountState = {
  selectedAccount: null,
  allAccounts: [],
  trackingAccounts: [],
  budgetAccounts: [],
  loanAccounts: [],
  loading: LoadingState.IDLE,
  error: null
};

function filterBudgetAccounts(accounts: Account[]) {
  return accounts.filter(
    (account) =>
      [BudgetAccountType.CHECKING, BudgetAccountType.SAVINGS, BudgetAccountType.CREDIT_CARD].includes(
        account.type as BudgetAccountType
      ) && !account.closed
  );
}

function filterTrackingAccounts(accounts: Account[]) {
  return accounts.filter(
    (account) =>
      [TrackingAccountType.ASSET, TrackingAccountType.LIABILITY].includes(account.type as TrackingAccountType) &&
      !account.closed
  );
}

function filterLoanAccounts(accounts: Account[]) {
  return accounts.filter(
    (account) => Object.values(LoanAccountType).includes(account.type as LoanAccountType) && !account.closed
  );
}

export const fetchAllAccounts = createAsyncThunk<Account[]>('accounts/fetchAllAccounts', async () => {
  return apiClient.get<Account[]>('accounts');
});

/** Opens an account, then reloads accounts and payees (the API adds its transfer payee). */
export const createAccount = createAsyncThunk<Account, NewAccount>('accounts/createAccount', async (account, { dispatch }) => {
  const created = await apiClient.post<Account>('accounts', account);
  await Promise.all([dispatch(fetchAllAccounts()), dispatch(fetchAllPayees())]);
  return created;
});

/** Saves name, bank, last digits and closed, then reloads accounts and payees. */
export const updateAccount = createAsyncThunk<Account, { id: string; edits: AccountEdits }>(
  'accounts/updateAccount',
  async ({ id, edits }, { dispatch }) => {
    const updated = await apiClient.patch<Account>(`accounts/${id}`, edits);
    await Promise.all([dispatch(fetchAllAccounts()), dispatch(fetchAllPayees())]);
    return updated;
  }
);

const accountSlice = createSlice({
  name: 'accounts',
  initialState,
  reducers: {
    setSelectedAccount: (state, action: PayloadAction<Account | null>) => {
      state.selectedAccount = action.payload;
    }
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchAllAccounts.pending, (state) => {
        state.loading = LoadingState.PENDING;
        state.error = null;
      })
      .addCase(fetchAllAccounts.fulfilled, (state, action) => {
        state.loading = LoadingState.SUCCESS;
        state.allAccounts = action.payload;
        state.budgetAccounts = filterBudgetAccounts(action.payload);
        state.trackingAccounts = filterTrackingAccounts(action.payload);
        state.loanAccounts = filterLoanAccounts(action.payload);
      })
      .addCase(fetchAllAccounts.rejected, (state, action) => {
        state.loading = LoadingState.ERROR;
        state.error = action.error.message ?? 'Failed to load accounts';
      });
  }
});

export const { setSelectedAccount } = accountSlice.actions;
export default accountSlice.reducer;

export const selectAccountInfoFromId = (state: RootState, id?: string) => {
  if (!id) {
    return {
      id: '',
      name: 'All Accounts',
      balance: state.accounts.allAccounts.reduce((sum, account) => sum + (account.balance ?? 0), 0)
    };
  }
  const account = state.accounts.allAccounts.find((item) => item.id === id);
  return { id: account?.id ?? '', name: account?.name ?? '', balance: account?.balance ?? 0 };
};

export const selectLoanAccounts = (state: RootState) => state.accounts.loanAccounts;

export const selectSettledLoans = createSelector(
  (state: RootState) => state.accounts.allAccounts,
  (accounts) =>
    accounts.filter(
      (account) => account.closed && Object.values(LoanAccountType).includes(account.type as LoanAccountType)
    )
);
