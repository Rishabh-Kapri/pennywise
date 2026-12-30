import { useEffect, useMemo, useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { fetchAllAccounts } from '@/features/accounts/store/accountSlice';
import { useAttempt } from '@/hooks/useAttempt';
import { useStable } from '@/hooks/useStable';
import { errorMessage, toast } from '@/utils';
import {
  bulkApproveTransactions,
  bulkDeleteTransactions,
  isVersionConflict,
  refreshTransactionList,
} from '../store/transactionSlice';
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
  // Each ticked row's version when it was ticked. A reload doesn't touch it, so
  // a delete can't take an edit that landed after the row was picked.
  const [ticked, setTicked] = useState<ReadonlyMap<string, number | undefined>>(() => new Map());
  const [deleting, attemptDelete] = useAttempt();
  const [approving, setApproving] = useState(false);
  const { reset: closeOpen } = open;
  const openId = open.txn?.id;

  // Only rows on screen count, so a delete can't reach one a search has hidden.
  const visibleIds = useMemo(() => rows.flatMap((txn) => (txn.id ? [txn.id] : [])), [rows]);
  const ids = useMemo(() => visibleIds.filter((id) => ticked.has(id)), [visibleIds, ticked]);
  // Only unapproved rows can be approved; the rest of a selection is left as it is.
  const approvableIds = useMemo(
    () =>
      rows.flatMap((txn) =>
        txn.id && ticked.has(txn.id) && txn.status === TransactionStatus.UNAPPROVED ? [txn.id] : [],
      ),
    [rows, ticked],
  );
  const allTicked = visibleIds.length > 0 && ids.length === visibleIds.length;

  const toggle = useStable((id: string) => {
    const version = rows.find((txn) => txn.id === id)?.version;
    setTicked((current) => {
      const next = new Map(current);
      if (!next.delete(id)) next.set(id, version);
      return next;
    });
  });
  const clear = () => setTicked(new Map());
  // Rows already ticked keep the version they were ticked at.
  const toggleAll = () =>
    setTicked((current) =>
      allTicked
        ? new Map()
        : new Map(
            rows.flatMap((txn) =>
              txn.id ? [[txn.id, current.has(txn.id) ? current.get(txn.id) : txn.version] as const] : [],
            ),
          ),
    );

  useEffect(() => {
    // An empty selection is kept as it is: a new one would draw every row again.
    setTicked((current) => (current.size > 0 ? new Map() : current));
  }, [filters, accountId, budgetId]);

  // Reloads the list and unticks what changed or is no longer in it, so
  // deleting a changed row takes a fresh tick.
  const untickChanged = async () => {
    dispatch(fetchAllAccounts()); // the change can move a balance too
    const list = await dispatch(refreshTransactionList()).unwrap().catch(() => null);
    const versions = new Map((list?.data ?? []).map((txn) => [txn.id, txn.version]));
    setTicked((current) => new Map([...current].filter(([id, version]) => versions.get(id) === version)));
  };

  const deleteAll = async () => {
    const label = countLabel(ids.length);
    if (!window.confirm(`Delete ${label}? A transfer's other side is deleted with it.`)) return;
    await attemptDelete(`Couldn't delete ${label}`, async () => {
      try {
        await dispatch(bulkDeleteTransactions(Object.fromEntries(ids.map((id) => [id, ticked.get(id)])))).unwrap();
      } catch (err) {
        if (!isVersionConflict(err)) throw err;
        await untickChanged();
        throw new Error(
          'Nothing was deleted, because something changed after you selected it. Check the rows that are no longer ticked, then select them again.',
        );
      }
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
    ticked,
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
