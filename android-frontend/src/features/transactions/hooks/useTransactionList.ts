import { useCallback, useMemo } from 'react';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { groupByDay } from '../dayGroups';
import { hasActiveFilters, transactionListQuery, type TransactionFilters } from '../filters';
import { fetchAllTransactions } from '../store/transactionSlice';
import { useTransactionPages } from './useTransactionPages';

/**
 * The transactions a set of filters and a search show, by day. Filters are
 * applied by the API, like the web's; without any the store's list is shown.
 */
export function useTransactionList(filters: TransactionFilters, search: string) {
  const dispatch = useAppDispatch();
  const { transactions, nextCursor, loadingMore, loading, error } = useAppSelector((state) => state.transactions);

  const filtered = hasActiveFilters(filters);
  const query = useMemo(() => (filtered ? transactionListQuery(filters, { limit: 50 }) : null), [filtered, filters]);
  const pages = useTransactionPages(query);
  const source = filtered ? pages.items : transactions;

  const categoryGroups = useAppSelector((state) => state.categories.allCategoryGroups);
  const shown = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return source;
    const matching = new Set(
      categoryGroups
        .flatMap((group) => group.categories)
        .filter((category) => category.name.toLowerCase().includes(q))
        .map((category) => category.id)
    );
    return source.filter((txn) => {
      if (txn.categoryParts?.some((part) => matching.has(part.categoryId))) return true;
      return [txn.payeeName, txn.accountName, txn.categoryName ?? '', txn.note ?? ''].some((value) =>
        (value ?? '').toLowerCase().includes(q)
      );
    });
  }, [search, source, categoryGroups]);
  const sections = useMemo(() => groupByDay(shown, filters.categoryIds), [shown, filters.categoryIds]);

  const reviewCount = useMemo(
    () => transactions.filter((txn) => txn.status === 'UNAPPROVED').length,
    [transactions]
  );

  const { reload } = pages;
  /** The filtered list is a copy of its own, so it needs loading again after a change. */
  const reloadFiltered = useCallback(async () => {
    if (filtered) await reload();
  }, [filtered, reload]);
  const refresh = useCallback(
    () => Promise.all([dispatch(fetchAllTransactions()), reloadFiltered()]),
    [dispatch, reloadFiltered]
  );

  const loadMore = () => {
    if (filtered) void pages.loadMore();
    else if (nextCursor && loadingMore !== 'pending') dispatch(fetchAllTransactions({ cursor: nextCursor }));
  };

  return {
    filtered,
    sections,
    /** every match, summed by the server; null until it answers */
    totals: filtered ? pages.totals : null,
    reviewCount,
    // 'idle' is the moment before the first load starts
    isLoading: (filtered ? pages.isLoading : loading === 'pending' || loading === 'idle') && source.length === 0,
    isLoadingMore: filtered ? pages.isLoadingMore : loadingMore === 'pending',
    error: filtered ? pages.error : loading === 'error' ? error : null,
    refresh,
    reloadFiltered,
    loadMore
  };
}
