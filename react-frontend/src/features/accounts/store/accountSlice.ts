import {
  createSelector,
  createAsyncThunk,
  createSlice,
} from '@reduxjs/toolkit';
import {
  BudgetAccountType,
  LoanAccountType,
  TrackingAccountType,
  type Account,
  type AccountState,
} from '../types/account.types';
import { apiClient, LoadingState } from '@/utils';
import type { RootState } from '@/app/store';
import { fetchAllPayees } from '@/features/payees/store/payeeSlice';

const initialState: AccountState = {
  allAccounts: [],
  trackingAccounts: [],
  budgetAccounts: [],
  loanAccounts: [],
  loading: LoadingState.IDLE,
  error: null,
};

function filterTrackingAccounts(accounts: Account[]) {
  return accounts.filter(
    (acc) =>
      [TrackingAccountType.ASSET, TrackingAccountType.LIABILITY].includes(
        acc.type as TrackingAccountType,
      ) && !acc.closed,
  );
}

function filterBudgetAccounts(accounts: Account[]) {
  return accounts.filter(
    (acc) =>
      [
        BudgetAccountType.SAVINGS,
        BudgetAccountType.CHECKING,
        BudgetAccountType.CREDIT_CARD,
      ].includes(acc.type as BudgetAccountType) && !acc.closed,
  );
}

function filterLoanAccounts(accounts: Account[]) {
  return accounts.filter(
    (acc) =>
      Object.values(LoanAccountType).includes(
        acc.type as LoanAccountType,
      ) && !acc.closed,
  );
}

export const fetchAllAccounts = createAsyncThunk<Account[]>(
  'accounts/fetchAllAccounts',
  async () => {
    const accounts = await apiClient.get<Account[] | null>('accounts');
    return accounts ?? [];
  },
);

/** A loan account starts with its (negative) balance; other accounts start at zero. */
export type NewAccount = Pick<Account, 'name' | 'type'> & Partial<Pick<Account, 'bank' | 'suffix' | 'balance' | 'budgetStartDate' | 'budgetOpeningBalance'>>;

/** Opens an account, then reloads the list (the API also adds its transfer payee). */
export const createAccount = createAsyncThunk<Account, NewAccount>(
  'accounts/createAccount',
  async (account, { dispatch }) => {
    const created = await apiClient.post<Account, NewAccount>('accounts', account);
    await Promise.all([dispatch(fetchAllAccounts()), dispatch(fetchAllPayees())]);
    return created;
  },
);

export type AccountEdits = Pick<Account, 'name' | 'type' | 'bank' | 'suffix' | 'closed'>;

/** Saves an account's editable fields (the type stays as is), then reloads accounts and payees. */
export const updateAccount = createAsyncThunk<Account, { id: string; edits: AccountEdits }>(
  'accounts/updateAccount',
  async ({ id, edits }, { dispatch }) => {
    const updated = await apiClient.patch<Account, AccountEdits>(`accounts/${id}`, edits);
    await Promise.all([dispatch(fetchAllAccounts()), dispatch(fetchAllPayees())]);
    return updated;
  },
);

const accountSlice = createSlice({
  name: 'accounts',
  initialState,
  reducers: {},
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
        state.error = null;
      })
      .addCase(fetchAllAccounts.rejected, (state, action) => {
        state.loading = LoadingState.ERROR;
        state.error = action.error.message ?? null;
        state.allAccounts = [];
        state.trackingAccounts = [];
        state.budgetAccounts = [];
        state.loanAccounts = [];
      });
  },
});

export default accountSlice.reducer;

export const selectAccountInfoFromId = (state: RootState, id: string) => {
  if (id === '') {
    return {
      id: '',
      name: 'All Accounts',
      balance: state.accounts.allAccounts.reduce(
        (a, b) => a + (b?.balance ?? 0),
        0,
      ),
    };
  } else {
    const account = state.accounts.allAccounts.find((acc) => acc.id === id);
    return {
      id: account?.id ?? '',
      name: account?.name ?? '',
      type: account?.type,
      bank: account?.bank,
      balance: account?.balance ?? 0,
    };
  }
};

export const selectLoanAccounts = (state: RootState) =>
  state.accounts.loanAccounts;

export const selectSettledLoans = createSelector(
  (state: RootState) => state.accounts.allAccounts,
  (accounts) =>
    accounts.filter(
      (acc) => acc.closed && !acc.deleted && Object.values(LoanAccountType).includes(acc.type as LoanAccountType),
    ),
);
