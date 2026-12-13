import { TransactionStatus } from './types';

/**
 * The web's transaction filters (react-frontend …/types/filter.types.ts),
 * sent to `GET /transactions/normalized`. Names are looked up from the store
 * when shown, so only ids are kept. The web's All/Any match toggle is left
 * out: the API doesn't read it.
 */
export interface TransactionFilters {
  note: string;
  dateFrom: string;
  dateTo: string;
  accountIds: string[];
  payeeIds: string[];
  categoryIds: string[];
  tagIds: string[];
  /** Only transactions waiting for the user's approval. */
  pendingOnly: boolean;
}

export const EMPTY_FILTERS: TransactionFilters = {
  note: '',
  dateFrom: '',
  dateTo: '',
  accountIds: [],
  payeeIds: [],
  categoryIds: [],
  tagIds: [],
  pendingOnly: false
};

export function hasActiveFilters(filters: TransactionFilters): boolean {
  return (
    filters.note.trim() !== '' ||
    filters.dateFrom !== '' ||
    filters.dateTo !== '' ||
    filters.accountIds.length > 0 ||
    filters.payeeIds.length > 0 ||
    filters.categoryIds.length > 0 ||
    filters.tagIds.length > 0 ||
    filters.pendingOnly
  );
}

export function countActiveFilters(filters: TransactionFilters): number {
  return (
    (filters.note.trim() ? 1 : 0) +
    (filters.dateFrom ? 1 : 0) +
    (filters.dateTo ? 1 : 0) +
    filters.accountIds.length +
    filters.payeeIds.length +
    filters.categoryIds.length +
    filters.tagIds.length +
    (filters.pendingOnly ? 1 : 0)
  );
}

/** First and last day of a YYYY-MM month. */
export function monthRange(month: string) {
  const [year, monthNumber] = month.split('-').map(Number);
  const lastDay = new Date(year, monthNumber, 0).getDate();
  return {
    dateFrom: `${month}-01`,
    dateTo: `${month}-${String(lastDay).padStart(2, '0')}`
  };
}

/** The query string of `transactions/normalized` for these filters. */
export function transactionListQuery(
  filters: TransactionFilters,
  page: { cursor?: string | null; limit?: number } = {}
): string {
  const params = new URLSearchParams();
  if (filters.accountIds.length) params.set('accountId[]', filters.accountIds.join(','));
  if (filters.categoryIds.length) params.set('categoryId[]', filters.categoryIds.join(','));
  if (filters.payeeIds.length) params.set('payeeId[]', filters.payeeIds.join(','));
  if (filters.tagIds.length) params.set('tagId[]', filters.tagIds.join(','));
  if (filters.note.trim()) params.set('note', filters.note.trim());
  if (filters.dateFrom) params.set('startDate', filters.dateFrom);
  if (filters.dateTo) params.set('endDate', filters.dateTo);
  if (filters.pendingOnly) params.set('status', TransactionStatus.UNAPPROVED);
  if (page.cursor) params.set('cursor', page.cursor);
  params.set('limit', String(page.limit ?? 30));
  return params.toString();
}
