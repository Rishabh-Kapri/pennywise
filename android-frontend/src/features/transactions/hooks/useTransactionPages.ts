import { useCallback, useEffect, useRef, useState } from 'react';
import { apiClient } from '../../../utils/api';
import type { AmountTotals, PaginationResponse } from '../../../utils/constants';
import type { Transaction } from '../types';
import { errorText } from '../../../utils/errors';

export type TransactionTotals = AmountTotals & { count: number };

/**
 * A filtered, paged transaction list kept by the screen rather than the store,
 * so a filtered view doesn't replace the main list. Off while `query` is null.
 * `query` is a `transactions/normalized` query string without its cursor.
 */
export function useTransactionPages(query: string | null) {
  const [items, setItems] = useState<Transaction[]>([]);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [isLoadingMore, setIsLoadingMore] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // the server sums every match, so these hold before the last page is loaded
  const [totals, setTotals] = useState<TransactionTotals | null>(null);
  // the newest request wins; an older one finishing late is dropped
  const requestId = useRef(0);

  const load = useCallback(async () => {
    if (query === null) {
      setItems([]);
      setNextCursor(null);
      setTotals(null);
      return;
    }
    const id = ++requestId.current;
    setIsLoading(true);
    setError(null);
    try {
      const res = await apiClient.get<PaginationResponse<Transaction[]>>(`transactions/normalized?${query}`);
      if (id !== requestId.current) return;
      setItems(res.data ?? []);
      setNextCursor(res.pagination?.nextCursor ?? null);
      // an API without totals: show nothing rather than a wrong ₹0
      setTotals(res.totals ? { ...res.totals, count: res.total } : null);
    } catch (err) {
      if (id !== requestId.current) return;
      setItems([]);
      setNextCursor(null);
      setTotals(null);
      setError(errorText(err, 'Failed to load transactions'));
    } finally {
      if (id === requestId.current) setIsLoading(false);
    }
  }, [query]);

  useEffect(() => {
    void load();
  }, [load]);

  const loadMore = useCallback(async () => {
    if (query === null || !nextCursor || isLoadingMore || isLoading) return;
    const id = requestId.current;
    setIsLoadingMore(true);
    try {
      const res = await apiClient.get<PaginationResponse<Transaction[]>>(
        `transactions/normalized?${query}&cursor=${encodeURIComponent(nextCursor)}`
      );
      if (id !== requestId.current) return;
      setItems((current) => {
        const seen = new Set(current.map((txn) => txn.id));
        return [...current, ...(res.data ?? []).filter((txn) => !seen.has(txn.id))];
      });
      setNextCursor(res.pagination?.nextCursor ?? null);
    } catch {
      // the next scroll to the end tries again
    } finally {
      setIsLoadingMore(false);
    }
  }, [query, nextCursor, isLoadingMore, isLoading]);

  return { items, totals, nextCursor, isLoading, isLoadingMore, error, reload: load, loadMore };
}
