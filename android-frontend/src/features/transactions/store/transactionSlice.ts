import { type PayloadAction, createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import { apiClient } from '../../../utils/api';
import type { PaginationResponse } from '../../../utils/constants';
import { setSelectedBudget } from '../../budget/store/budgetSlice';
import type { Transaction, TransactionDTO, TransactionLocationDTO, TransactionState, TransactionStatus } from '../types';

const initialState: TransactionState = {
  transactions: [],
  loading: 'idle',
  loadingMore: 'idle',
  nextCursor: null,
  total: 0,
  error: null
};

/** The first page, or the one after `cursor`. */
export const fetchAllTransactions = createAsyncThunk(
  'transactions/fetchAllTransactions',
  (page: { cursor?: string } | undefined) => {
    const params = new URLSearchParams({ ...page, limit: '30' });
    return apiClient.get<PaginationResponse<Transaction[]>>(`transactions/normalized?${params}`);
  }
);

export const createTransaction = createAsyncThunk('transactions/createTransaction', (txn: TransactionDTO) =>
  apiClient.post<TransactionDTO>('transactions', txn)
);

/**
 * The newest version the server has told this app about, per transaction.
 * Screens keep their own copies of a list, so after one write (a location pin,
 * say) a screen can still hold the older version; the newer one wins.
 */
const latestVersions = new Map<string, number>();

export function rememberVersion(id: string, version: number | undefined) {
  if (version) latestVersions.set(id, Math.max(version, latestVersions.get(id) ?? 0));
}

const lastWrites = new Map<string, Promise<unknown>>();

export function clearTransactionVersions() {
  latestVersions.clear();
  lastWrites.clear();
}

/**
 * Runs one transaction's writes one after another, so each sends the version
 * the previous one returned as If-Match. Two in flight together would both send
 * the old version and the second would be refused as a conflict.
 */
function writeVersion<T extends { version?: number } | null | void>(
  { id, version = 0 }: { id: string; version?: number },
  write: (options: { ifMatch?: number }) => Promise<T>
): Promise<T> {
  const visit = apiClient.scope?.budget;
  const next = (lastWrites.get(id) ?? Promise.resolve())
    .catch(() => undefined)
    .then(async () => {
      if (apiClient.scope?.budget !== visit) throw new Error('Budget changed');
      const saved = await write({ ifMatch: Math.max(version, latestVersions.get(id) ?? 0) || undefined });
      if (apiClient.scope?.budget === visit) rememberVersion(id, saved?.version);
      return saved;
    });
  lastWrites.set(id, next);
  const cleanup = () => {
    if (lastWrites.get(id) === next) lastWrites.delete(id);
  };
  void next.then(cleanup, cleanup);
  return next;
}

/** The server refused a write because the transaction changed after it was loaded. */
export function isVersionConflict(error: unknown): boolean {
  return !!error && typeof error === 'object' && 'code' in error && error.code === 'TRANSACTION_VERSION_CONFLICT';
}

export const updateTransaction = createAsyncThunk(
  'transactions/updateTransaction',
  ({ version, ...txn }: TransactionDTO & { id: string }) =>
    writeVersion({ id: txn.id, version }, (options) =>
      apiClient.patch<TransactionDTO>(`transactions/${txn.id}`, txn, options)
    )
);

export const deleteTransactionById = createAsyncThunk(
  'transactions/deleteTransactionById',
  async (txn: { id: string; version?: number }) => {
    await writeVersion(txn, (options) => apiClient.delete<void>(`transactions/${txn.id}`, options));
    latestVersions.delete(txn.id);
  }
);

export const updateTransactionLocation = createAsyncThunk(
  'transactions/updateTransactionLocation',
  ({ location, ...txn }: { id: string; location: TransactionLocationDTO; version?: number }) =>
    writeVersion(txn, (options) => apiClient.patch<Transaction>(`transactions/${txn.id}/location`, location, options))
);

export const updateTransactionStatus = createAsyncThunk(
  'transactions/updateTransactionStatus',
  ({ status, ...txn }: { id: string; status: TransactionStatus; version?: number }) =>
    writeVersion(txn, (options) =>
      apiClient.patch<{ version?: number } | null>(`transactions/${txn.id}/status`, { status }, options)
    )
);

function changeRow(state: TransactionState, id: string | undefined, changes: Partial<Transaction>, version?: number) {
  const txn = state.transactions.find((item) => item.id === id);
  if (txn) Object.assign(txn, changes, version && { version });
}

const transactionSlice = createSlice({
  name: 'transactions',
  initialState,
  reducers: {
    payerSaved(state, { payload }: PayloadAction<{ id: string; version: number }>) {
      const txn = state.transactions.find((t) => t.id === payload.id);
      if (txn && (txn.version ?? 0) < payload.version) txn.version = payload.version;
    }
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchAllTransactions.pending, (state, { meta }) => {
        // the rows stay up until the new ones land
        state[meta.arg?.cursor ? 'loadingMore' : 'loading'] = 'pending';
        if (!meta.arg?.cursor) state.nextCursor = null;
        state.error = null;
      })
      // another budget's rows must not linger while the new ones load
      .addCase(setSelectedBudget, (state) => {
        state.transactions = [];
        state.nextCursor = null;
      })
      .addCase(fetchAllTransactions.fulfilled, (state, { meta, payload }) => {
        const rows = payload.data ?? [];
        state.transactions = meta.arg?.cursor ? [...state.transactions, ...rows] : rows;
        state[meta.arg?.cursor ? 'loadingMore' : 'loading'] = 'success';
        state.nextCursor = payload.pagination.nextCursor ?? null;
        state.total = payload.total;
      })
      .addCase(fetchAllTransactions.rejected, (state, { meta, error }) => {
        state[meta.arg?.cursor ? 'loadingMore' : 'loading'] = 'error';
        // a failed next page leaves the list as it is; scrolling to the end asks again
        if (!meta.arg?.cursor) state.error = error.message ?? 'Failed to load transactions';
      })
      .addCase(updateTransactionStatus.fulfilled, (state, { meta, payload }) =>
        changeRow(state, meta.arg.id, { status: meta.arg.status }, payload?.version)
      )
      .addCase(updateTransactionLocation.fulfilled, (state, { payload }) => {
        const { locationLat = null, locationLng = null, locationName = null, locationSource = null } = payload;
        changeRow(state, payload.id, { locationLat, locationLng, locationName, locationSource }, payload.version);
      });
  }
});

export const { payerSaved } = transactionSlice.actions;
export default transactionSlice.reducer;
