import { useCallback, useEffect, useMemo, useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { fetchAllAccounts } from '@/features/accounts/store/accountSlice';
import { useAttempt } from '@/hooks/useAttempt';
import { errorMessage, toast } from '@/utils';
import { bulkApproveTransactions, bulkDeleteTransactions } from '../store/transactionSlice';
import type { TransactionFilters } from '../types/filter.types';
import { TransactionStatus, type Transaction } from '../types/transaction.types';
import type { OpenTransaction } from './useOpenTransaction';

const countLabel = (count: number) => `${count} transaction${count === 1 ? '' : 's'}`;

export type BulkSelection = ReturnType<typeof useBulkSelection>;

interface Scope {
  accountId: string;
  budgetId: string;
  filters: TransactionFilters;
}

/** The ticked rows, and what can be done to all of them. A change of scope clears them. */
export function useBulkSelection(
  rows: Transaction[],
  { accountId, budgetId, filters }: Scope,
  open: OpenTransaction,
  reloadList: () => void,
) {
  const dispatch = useAppDispatch();
  const [tickedIds, setTickedIds] = useState<Set<string>>(() => new Set());
  const [deleting, attemptDelete] = useAttempt();
  const [approving, setApproving] = useState(false);
  const { reset: closeOpen } = open;
  const openId = open.txn?.id;

  // Only rows on screen count, so a delete can't reach one a search has hidden.
  const visibleIds = useMemo(() => rows.flatMap((txn) => (txn.id ? [txn.id] : [])), [rows]);
  const ids = useMemo(() => visibleIds.filter((id) => tickedIds.has(id)), [visibleIds, tickedIds]);
  // Only unapproved rows can be approved; the rest of a selection is left as it is.
  const approvableIds = useMemo(
    () =>
      rows.flatMap((txn) =>
        txn.id && tickedIds.has(txn.id) && txn.status === TransactionStatus.UNAPPROVED ? [txn.id] : [],
      ),
    [rows, tickedIds],
  );
  const allTicked = visibleIds.length > 0 && ids.length === visibleIds.length;

  const toggle = useCallback((id: string) => {
    setTickedIds((current) => {
      const next = new Set(current);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  }, []);
  const clear = () => setTickedIds(new Set());
  const toggleAll = () => setTickedIds(new Set(allTicked ? [] : visibleIds));

  useEffect(() => {
    // An empty selection is kept as it is: a new one would draw every row again.
    setTickedIds((current) => (current.size > 0 ? new Set() : current));
  }, [filters, accountId, budgetId]);

  const deleteAll = async () => {
    const label = countLabel(ids.length);
    if (!window.confirm(`Delete ${label}? A transfer's other side is deleted with it.`)) return;
    await attemptDelete(`Couldn't delete ${label}`, async () => {
      await dispatch(bulkDeleteTransactions(ids)).unwrap();
      toast.success(`${label} deleted`);
      if (openId && ids.includes(openId)) closeOpen();
      clear();
      reloadList();
      dispatch(fetchAllAccounts());
    }, 'Nothing was deleted. Please try again.');
  };

  const approveAll = async () => {
    setApproving(true);
    try {
      await dispatch(bulkApproveTransactions(approvableIds)).unwrap();
      toast.success(`${countLabel(approvableIds.length)} approved`);
      if (openId && approvableIds.includes(openId)) closeOpen();
      clear();
    } catch (err) {
      toast.error(errorMessage(err, 'Approval failed. Check the selected transactions.'));
    } finally {
      reloadList();
      setApproving(false);
    }
  };

  return {
    tickedIds,
    ids,
    approvableIds,
    allTicked,
    hasRows: visibleIds.length > 0,
    deleting,
    approving,
    toggle,
    toggleAll,
    clear,
    deleteAll,
    approveAll,
  };
}
