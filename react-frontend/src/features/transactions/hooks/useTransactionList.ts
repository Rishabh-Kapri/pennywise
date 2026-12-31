import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useLocation } from 'react-router-dom';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { LoadingState } from '@/utils';
import { fetchAllTransaction, fetchPendingApprovalCount, loadTransactionList } from '../store/transactionSlice';
import { EMPTY_FILTERS, type TransactionFilters, type TransactionsLocationState } from '../types/filter.types';
import { TransactionStatus } from '../types/transaction.types';

/** The filters and the list they load, which an account's page scopes to that account. */
export function useTransactionList(accountId: string, budgetId: string) {
  const dispatch = useAppDispatch();
  const { loading, loadingMore, nextCursor } = useAppSelector((state) => state.transactions);

  // Other screens can open this one pre-filtered (Payees → "View transactions").
  const { payeeFilter: payee, period } = (useLocation().state as TransactionsLocationState | null) ?? {};
  const [filters, setFilters] = useState<TransactionFilters>(() => ({
    ...EMPTY_FILTERS,
    ...(payee && { payeeIds: [payee.id], payeeNames: [payee.name] }),
    ...(period && { dateFrom: period.startDate, dateTo: period.endDate }),
    ...(period?.category && { categoryIds: [period.category.id], categoryNames: [period.category.name] }),
  }));
  const listArgs = useMemo(
    () => ({
      ...filters,
      accountIds: accountId ? [accountId] : filters.accountIds,
      startDate: filters.dateFrom,
      endDate: filters.dateTo,
      status: filters.pendingOnly ? TransactionStatus.UNAPPROVED : undefined,
    }),
    [filters, accountId],
  );

  const reload = useCallback(() => void dispatch(fetchAllTransaction(listArgs)), [dispatch, listArgs]);

  const loadMore = useCallback(() => {
    if (!nextCursor || [loading, loadingMore].includes(LoadingState.PENDING)) return;
    dispatch(fetchAllTransaction({ ...listArgs, cursor: nextCursor }));
  }, [dispatch, listArgs, loading, loadingMore, nextCursor]);

  // An opened page loads at once; a changed filter waits for the next change.
  const opened = useRef({ page: '', listArgs });
  useEffect(() => {
    const page = `${budgetId}/${accountId}`;
    if (opened.current.page !== page) {
      opened.current = { page, listArgs };
      dispatch(loadTransactionList(listArgs));
    }
    if (opened.current.listArgs === listArgs) return;
    const timer = setTimeout(reload, 500);
    return () => clearTimeout(timer);
  }, [accountId, budgetId, dispatch, listArgs, reload]);

  // Every reload and edit, including websocket updates, ends by setting loading to SUCCESS.
  useEffect(() => {
    if (loading === LoadingState.SUCCESS) dispatch(fetchPendingApprovalCount(accountId));
  }, [dispatch, loading, accountId, budgetId]);

  return { filters, setFilters, listArgs, reload, loadMore };
}
