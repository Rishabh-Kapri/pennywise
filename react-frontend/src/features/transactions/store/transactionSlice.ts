import { type PayloadAction, createAsyncThunk, createSelector, createSlice, type ThunkDispatch, type UnknownAction } from '@reduxjs/toolkit';
import type {
  Transaction,
  TransactionDTO,
  TransactionLocationDTO,
  TransactionState,
  TransactionStatusDTO,
} from '../types/transaction.types';
import { TransactionStatus } from '../types/transaction.types';
import { setSelectedBudget } from '@/features/budget/store/budgetSlice';
import { apiClient, errorMessage, LoadingState } from '@/utils';
import { type PaginationResponse } from '@/utils/common.constants';

const initialState: TransactionState = {
  transactions: [],
  optimisticTransactions: {},
  loading: LoadingState.IDLE,
  loadingMore: LoadingState.IDLE,
  nextCursor: null,
  total: 0,
  pendingApprovalCount: 0,
  error: null,
  query: null,
  requestId: null,
};

export type FetchTransactionArgs = {
  accountIds?: string[];
  categoryIds?: string[];
  payeeIds?: string[];
  tagIds?: string[];
  note?: string;
  startDate?: string;
  endDate?: string;
  status?: TransactionStatus;
  cursor?: string;
  limit?: number;
};

type UpdateTransactionArgs = {
  payload: TransactionDTO;
  optimisticTransaction: Transaction;
};

type TransactionsRoot = {
  transactions: TransactionState;
  budgets: { visit: number };
  auth: { sessionId: string | null };
};

// Keep the server's rows intact while showing the latest edit. Rejecting that
// edit just uncovers the last confirmation, even after several queued saves.
export const selectTransactionRows = createSelector(
  [(state: TransactionsRoot) => state.transactions.transactions,
    (state: TransactionsRoot) => state.transactions.optimisticTransactions],
  (rows, edits) => {
    if (!Object.keys(edits).length) return rows;
    return rows.map((row) => {
      const edit = row.id && edits[row.id];
      return edit && edit.version === row.version ? edit : row;
    });
  },
);

type WriteTarget = Pick<Transaction, 'version' | 'pendingEditId'> & { id: string };
type WriteContext = { getState: () => TransactionsRoot; requestId: string };
type Written = { version?: number };
const writeQueues = new Map<string, { requestId: string; result: Promise<Written> }>();

// Serialize writes, but only inherit a version from a save whose optimistic
// changes the editor actually saw. A list reload cannot advance a draft.
function queueWrite<T extends Written>(
  { id, version, pendingEditId }: WriteTarget,
  { getState, requestId }: WriteContext,
  write: (ifMatch: number) => Promise<T>,
): Promise<T> {
  const { budgets, auth } = getState();
  const previous = writeQueues.get(id);
  const result = (async () => {
    let ifMatch = version;
    if (previous) {
      const saved = await previous.result.catch(() => undefined);
      if (previous.requestId === pendingEditId && saved?.version != null) ifMatch = saved.version;
    }
    const current = getState();
    if (current.budgets.visit !== budgets.visit || current.auth.sessionId !== auth.sessionId) {
      throw new Error('This budget is no longer open.');
    }
    if (ifMatch == null) throw new Error('Refresh to load the current transaction version.');
    return write(ifMatch);
  })();
  writeQueues.set(id, { requestId, result });
  const finish = () => {
    if (writeQueues.get(id)?.requestId === requestId) writeQueues.delete(id);
  };
  void result.then(finish, finish);
  return result;
}

/** The server refused a write because the transaction changed after it was loaded. */
export function isVersionConflict(error: unknown): boolean {
  return (
    !!error && typeof error === 'object' && 'code' in error && error.code === 'TRANSACTION_VERSION_CONFLICT'
  );
}

type ListRequest = FetchTransactionArgs | { firstPageQuery: string; cursor?: never };

/** The query string of `transactions/normalized` for these filters. */
export function transactionListQuery(args: ListRequest = {}): string {
  if ('firstPageQuery' in args) return args.firstPageQuery;
  const params = new URLSearchParams();

  if (args.accountIds && args.accountIds.length > 0) {
    params.set('accountId[]', args.accountIds.join(','));
  }
  if (args.categoryIds && args.categoryIds.length > 0) {
    params.set('categoryId[]', args.categoryIds.join(','));
  }
  if (args.payeeIds && args.payeeIds.length > 0) {
    params.set('payeeId[]', args.payeeIds.join(','));
  }
  if (args.tagIds && args.tagIds.length > 0) {
    params.set('tagId[]', args.tagIds.join(','));
  }
  if (args.note && args.note.trim()) {
    params.set('note', args.note);
  }
  if (args.startDate && args.startDate.trim()) {
    params.set('startDate', args.startDate);
  }
  if (args.endDate && args.endDate.trim()) {
    params.set('endDate', args.endDate);
  }
  if (args.status) {
    params.set('status', args.status);
  }
  if (args.cursor) {
    params.set('cursor', args.cursor);
  }
  params.set('limit', String(args.limit ?? 30));
  return params.toString();
}

export const fetchAllTransaction = createAsyncThunk<
  PaginationResponse<Transaction[]>,
  ListRequest | undefined
>('transactions/fetchAllTransactions', async (args = {}) => {
  return await apiClient.get<PaginationResponse<Transaction[]>>(`transactions/normalized?${transactionListQuery(args)}`);
});

/** Read the active filters and account when a write finishes. Pagination never replaces this query. */
export const refreshTransactionList =
  () => (dispatch: ThunkDispatch<TransactionsRoot, unknown, UnknownAction>, getState: () => TransactionsRoot) => {
    const { query } = getState().transactions;
    return dispatch(fetchAllTransaction(query ? { firstPageQuery: query } : undefined));
  };

/** Loads a list for a page that just opened, unless app start is already loading the same one. */
export const loadTransactionList =
  (args: FetchTransactionArgs) =>
  (dispatch: ThunkDispatch<TransactionsRoot, unknown, UnknownAction>, getState: () => TransactionsRoot) => {
    const { query, loading, requestId } = getState().transactions;
    if (requestId && loading === LoadingState.PENDING && query === transactionListQuery(args)) return;
    void dispatch(fetchAllTransaction(args));
  };

/** The server's count: the list is paginated, so the loaded rows can't give it. */
export const fetchPendingApprovalCount = createAsyncThunk<number, string | undefined>(
  'transactions/fetchPendingApprovalCount',
  async (accountId) => {
    const params = new URLSearchParams({ status: TransactionStatus.UNAPPROVED, limit: '1' });
    if (accountId) params.set('accountId[]', accountId);
    const res = await apiClient.get<PaginationResponse<Transaction[]>>(`transactions/normalized?${params}`);
    return res.total;
  },
);

export const deleteTransactionById = createAsyncThunk<void, WriteTarget, { state: TransactionsRoot }>(
  'transactions/deleteTransaction',
  async (target, context) => {
    await queueWrite(target, context, async (ifMatch) => {
      await apiClient.delete(`transactions/${target.id}`, { ifMatch });
      return {};
    });
  },
);

export const bulkApproveTransactions = createAsyncThunk<{ approved: number }, string[], { state: TransactionsRoot }>(
  'transactions/bulkApproveTransactions',
  async (ids, { getState }) => {
    const rows = getState().transactions.transactions;
    const versions = Object.fromEntries(ids.map((id) => [id, rows.find((txn) => txn.id === id)?.version]));
    if (Object.values(versions).some((version) => version == null)) throw new Error('Refresh to load current versions.');
    return apiClient.post<{ approved: number }, { versions: typeof versions }>('transactions/bulk-approve', { versions });
  },
);

export const bulkDeleteTransactions = createAsyncThunk<{ deleted: number }, string[]>(
  'transactions/bulkDeleteTransactions',
  async (ids) => apiClient.post<{ deleted: number }, { ids: string[] }>('transactions/bulk-delete', { ids }),
);

export const createTransaction = createAsyncThunk<TransactionDTO, TransactionDTO>(
  'transactions/createTransaction',
  async (transaction: TransactionDTO) => {
    const url = `transactions`;
    return await apiClient.post(url, transaction);
  },
);

export const updateTransaction = createAsyncThunk<
  TransactionDTO & { version?: number },
  UpdateTransactionArgs,
  { state: TransactionsRoot }
>('transactions/updateTransaction', async ({ payload, optimisticTransaction }, context) => {
  const id = payload.id;
  if (!id) throw new Error('Missing transaction id.');
  return queueWrite({ ...optimisticTransaction, id }, context, (ifMatch) =>
    apiClient.patch<TransactionDTO & Written>(`transactions/${id}`, payload, { ifMatch }),
  );
});

export const updateTransactionLocation = createAsyncThunk<
  Transaction,
  WriteTarget & { location: TransactionLocationDTO },
  { state: TransactionsRoot }
>('transactions/updateTransactionLocation', async (target, context) =>
  queueWrite(target, context, (ifMatch) =>
    apiClient.patch<Transaction>(`transactions/${target.id}/location`, target.location, { ifMatch }),
  ),
);

export const updateTransactionStatus = createAsyncThunk<
  TransactionStatusDTO & Written,
  TransactionStatusDTO & WriteTarget,
  { state: TransactionsRoot }
>('transactions/updateTransactionStatus', async (target, context) => {
  const { id, status } = target;
  return queueWrite(target, context, async (ifMatch) => {
    const res = await apiClient.patch<Written | null>(`transactions/${id}/status`, { status }, { ifMatch });
    return { id, status, version: res?.version };
  });
});

export function locationFields(txn: Transaction) {
  return {
    locationLat: txn.locationLat ?? null,
    locationLng: txn.locationLng ?? null,
    locationName: txn.locationName ?? null,
    locationSource: txn.locationSource ?? null,
    version: txn.version,
  };
}

const transactionSlice = createSlice({
  name: 'transactions',
  initialState,
  reducers: {
    payerSaved(state, { payload }: PayloadAction<{ id: string; version: number }>) {
      const txn = state.transactions.find((t) => t.id === payload.id);
      if (txn && txn.version != null && txn.version + 1 === payload.version) txn.version = payload.version;
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(fetchAllTransaction.pending, (state, action) => {
        const isLoadingMore = Boolean(action.meta.arg?.cursor);
        state.requestId = action.meta.requestId;

        if (isLoadingMore) {
          state.loadingMore = LoadingState.PENDING;
        } else {
          const query = transactionListQuery(action.meta.arg);
          state.loading = LoadingState.PENDING;
          state.loadingMore = LoadingState.IDLE;
          // Reloading the same list keeps its rows up until the new ones land.
          if (state.query !== query) state.transactions = [];
          state.query = query;
          state.nextCursor = null;
        }

        state.error = null;
      })
      // Another budget's rows must not linger while the new ones load.
      .addCase(setSelectedBudget, (state) => {
        state.transactions = [];
        state.optimisticTransactions = {};
        state.nextCursor = null;
        state.query = null;
      })
      .addCase(fetchAllTransaction.fulfilled, (state, action) => {
        // A slower answer to a list that has been replaced since.
        if (state.requestId !== action.meta.requestId) return;
        const isLoadingMore = Boolean(action.meta.arg?.cursor);
        // A slow list started before a successful write must not undo it.
        const current = new Map(state.transactions.map((txn) => [txn.id, txn]));
        const data = (action.payload.data ?? []).map((txn) => {
          const row = current.get(txn.id);
          return row && (row.version ?? 0) > (txn.version ?? 0) ? row : txn;
        });

        if (isLoadingMore) {
          state.transactions.push(...data);
          state.loadingMore = LoadingState.SUCCESS;
        } else {
          state.transactions = data;
          state.loading = LoadingState.SUCCESS;
          state.loadingMore = LoadingState.SUCCESS;
        }

        state.nextCursor = action.payload.pagination.nextCursor ?? '';
        state.total = action.payload.total;
        state.error = null;
      })
      .addCase(fetchAllTransaction.rejected, (state, action) => {
        if (state.requestId !== action.meta.requestId) return;
        const isLoadingMore = Boolean(action.meta.arg?.cursor);
        if (isLoadingMore) {
          state.loadingMore = LoadingState.ERROR;
        } else {
          state.loading = LoadingState.ERROR;
        }
        state.error = action.error.message ?? 'Failed to load transactions';
      })
      .addCase(fetchPendingApprovalCount.fulfilled, (state, action) => {
        state.pendingApprovalCount = action.payload;
      })
      .addCase(deleteTransactionById.pending, (state) => {
        state.loading = LoadingState.PENDING;
        state.error = null;
      })
      .addCase(deleteTransactionById.fulfilled, (state) => {
        state.loading = LoadingState.SUCCESS;
      })
      .addCase(deleteTransactionById.rejected, (state, action) => {
        state.loading = LoadingState.ERROR;
        state.error = errorMessage(action.error, 'Failed to delete transaction');
      })
      .addCase(createTransaction.pending, (state) => {
        state.loading = LoadingState.PENDING;
        state.error = null;
      })
      .addCase(createTransaction.fulfilled, (state) => {
        state.loading = LoadingState.SUCCESS;
        state.error = null;
      })
      .addCase(createTransaction.rejected, (state, action) => {
        state.loading = LoadingState.ERROR;
        state.error = action.error.message ?? 'Failed to create transaction';
      })
      .addCase(updateTransaction.pending, (state, action) => {
        state.loading = LoadingState.PENDING;
        state.error = null;
        const { payload, optimisticTransaction } = action.meta.arg;
        if (payload.id) {
          state.optimisticTransactions[payload.id] = {
            ...optimisticTransaction, amount: payload.amount, pendingEditId: action.meta.requestId,
          };
        }
      })
      .addCase(updateTransaction.fulfilled, (state, action) => {
        state.loading = LoadingState.SUCCESS;
        state.error = null;
        const { payload, optimisticTransaction } = action.meta.arg;
        const id = payload.id;
        if (!id) return;
        const edit = state.optimisticTransactions[id];
        const version = action.payload?.version ?? optimisticTransaction.version;
        if (edit?.pendingEditId === action.meta.requestId) delete state.optimisticTransactions[id];
        else if (edit && edit.version === optimisticTransaction.version) edit.version = version;
        const index = state.transactions.findIndex((txn) => txn.id === id);
        if (index !== -1 && (state.transactions[index].version ?? 0) < (version ?? 0)) {
          state.transactions[index] = { ...optimisticTransaction, amount: payload.amount, version, pendingEditId: undefined };
        }
      })
      .addCase(updateTransaction.rejected, (state, action) => {
        state.loading = LoadingState.ERROR;
        state.error = errorMessage(action.error, 'Failed to update transaction');
        const id = action.meta.arg.payload.id;
        if (id && state.optimisticTransactions[id]?.pendingEditId === action.meta.requestId) {
          delete state.optimisticTransactions[id];
        }
      })
      .addCase(updateTransactionLocation.fulfilled, (state, action) => {
        const transaction = state.transactions.find((txn) => txn.id === action.payload.id);
        if (transaction && (transaction.version ?? 0) < (action.payload.version ?? 0)) {
          Object.assign(transaction, locationFields(action.payload));
        }
      })
      .addCase(updateTransactionLocation.rejected, (state, action) => {
        state.error = action.error.message ?? 'Failed to update transaction location';
      })
      .addCase(updateTransactionStatus.pending, (state) => {
        state.loading = LoadingState.PENDING;
        state.error = null;
      })
      .addCase(updateTransactionStatus.fulfilled, (state, action) => {
        state.loading = LoadingState.SUCCESS;
        state.error = null;
        const transaction = state.transactions.find((txn) => txn.id === action.payload.id);
        if (transaction && (transaction.version ?? 0) < (action.payload.version ?? 0)) {
          transaction.status = action.payload.status;
          if (typeof action.payload.version === 'number') transaction.version = action.payload.version;
        }
      })
      .addCase(updateTransactionStatus.rejected, (state, action) => {
        state.loading = LoadingState.ERROR;
        state.error = action.error.message ?? 'Failed to update transaction status';
      });
  },
});

export const { payerSaved } = transactionSlice.actions;
export default transactionSlice.reducer;
