import { createSelector, createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import {
  BudgetAccountType,
  LoanAccountType,
  TrackingAccountType,
  type Account,
  type AccountState,
} from '../types/account.types';
import { apiClient, LoadingState } from '@/utils';
import { addLoadingCases } from '@/utils/loadingCases';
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

const TRACKING_TYPES: string[] = [TrackingAccountType.ASSET, TrackingAccountType.LIABILITY];
const BUDGET_TYPES: string[] = [BudgetAccountType.SAVINGS, BudgetAccountType.CHECKING, BudgetAccountType.CREDIT_CARD];
const LOAN_TYPES: string[] = Object.values(LoanAccountType);

const openOfType = (accounts: Account[], types: string[]) =>
  accounts.filter((acc) => types.includes(acc.type) && !acc.closed);

export const fetchAllAccounts = createAsyncThunk<Account[]>(
  'accounts/fetchAllAccounts',
  async () => (await apiClient.get<Account[] | null>('accounts')) ?? [],
);

/** A loan account starts with its (negative) balance; other accounts start at zero. */
export type NewAccount = Pick<Account, 'name' | 'type'> &
  Partial<Pick<Account, 'bank' | 'suffix' | 'balance' | 'budgetStartDate' | 'budgetOpeningBalance'>>;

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
    const setAccounts = (state: AccountState, accounts: Account[]) => {
      state.allAccounts = accounts;
      state.budgetAccounts = openOfType(accounts, BUDGET_TYPES);
      state.trackingAccounts = openOfType(accounts, TRACKING_TYPES);
      state.loanAccounts = openOfType(accounts, LOAN_TYPES);
    };
    addLoadingCases(
      builder,
      fetchAllAccounts,
      null,
      (state, action) => {
        setAccounts(state, action.payload);
        state.error = null;
      },
      (state) => setAccounts(state, []),
    );
  },
});

export default accountSlice.reducer;

export const selectLoanAccounts = (state: RootState) => state.accounts.loanAccounts;

export const selectSettledLoans = createSelector(
  (state: RootState) => state.accounts.allAccounts,
  (accounts) => accounts.filter((acc) => acc.closed && !acc.deleted && LOAN_TYPES.includes(acc.type)),
);
